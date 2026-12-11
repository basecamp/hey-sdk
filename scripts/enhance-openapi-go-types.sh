#!/usr/bin/env bash
# enhance-openapi-go-types.sh — Post-process openapi.json with Go-specific type hints
#
# Adds source-derived OpenAPI/Go annotations for downstream generators:
#   - @heyNullable members → x-hey-nullable, spelled the OpenAPI 3.1 way: type [T, "null"],
#     or anyOf [$ref, null] for a member that names another schema
#   - format: date-time → time.Time
#   - format: date → types.Date
#   The format is the spec's word (a Smithy timestamp, or @heyWireFormat("date")); a
#   member's name says nothing, so a string is never typed from its suffix.
#   - Optional booleans in request bodies → *bool (nil vs false distinction)
#   - Optional timestamps → omitzero, so a time nobody set is not reported as one
set -euo pipefail

OPENAPI_FILE="${1:-openapi.json}"

if ! command -v jq &> /dev/null; then
    echo "ERROR: jq is required but not installed."
    exit 1
fi

# Pass 1: Nullable members plus time and date type hints for all properties
jq '
  # Walk all properties in schemas
  (.components.schemas // {}) |= with_entries(
    .value |= (
      if .properties then
        .properties |= with_entries(
          # A narrow Smithy member trait records observed explicit JSON nulls.
          if .value["x-hey-nullable"] != null then
            .value += {"x-go-type-skip-optional-pointer": false}
          else .
          end
          # Instants: format date-time → time.Time
          | if (.value.type == "string") and (.value.format == "date-time") then
            .value += {"x-go-type": "time.Time", "x-go-type-import": {"path": "time"}}
          # Calendar days: format date → types.Date
          elif (.value.type == "string") and (.value.format == "date") then
            .value += {"x-go-type": "types.Date", "x-go-type-import": {"path": "github.com/basecamp/hey-sdk/go/pkg/types"}}
          else .
          end
        )
      else .
      end
    )
  )
' "$OPENAPI_FILE" > "${OPENAPI_FILE}.tmp" && mv "${OPENAPI_FILE}.tmp" "$OPENAPI_FILE"

# MessageReceivedVia.contact is conditionally absent on the wire. Go's global
# prefer-skip-optional-pointer setting would otherwise turn that absence into a zero Contact,
# which re-encodes as {"id":0}. Preserve this response member as a pointer without changing
# the established value types of every optional response object.
jq '
  (.components.schemas.MessageReceivedVia // error("MessageReceivedVia schema is missing")) as $delivery
  | if ($delivery.properties.contact // null) == null then
      error("MessageReceivedVia.contact is missing")
    elif (($delivery.required // []) | index("contact")) != null then
      error("MessageReceivedVia.contact must remain optional")
    else
      .components.schemas.MessageReceivedVia.properties.contact +=
        {"x-go-type-skip-optional-pointer": false}
    end
' "$OPENAPI_FILE" > "${OPENAPI_FILE}.tmp" && mv "${OPENAPI_FILE}.tmp" "$OPENAPI_FILE"

# These members go to updates that change only the keys sent, where an empty value clears the
# field (an empty group, no auto responder reply, no name tag) and an absent key leaves it
# alone. A request member otherwise keeps omitempty, which drops the empty value too, so each
# is a pointer: nil leaves the key out and a pointer to an empty value sends it.
jq '
  reduce (
    ["ContactGroupParams", "contacts", "array"],
    ["AutoResponderParams", "content", "string"],
    ["NameTagParams", "content", "string"]
  ) as [$schema, $member, $type] (.;
    (.components.schemas[$schema] // error("\($schema) schema is missing")) as $params
    | if ($params.properties[$member].type // null) != $type then
        error("\($schema).\($member) must be a \($type)")
      elif (($params.required // []) | index($member)) != null then
        error("\($schema).\($member) must remain optional")
      else
        .components.schemas[$schema].properties[$member] +=
          {"x-go-type-skip-optional-pointer": false}
      end
  )
' "$OPENAPI_FILE" > "${OPENAPI_FILE}.tmp" && mv "${OPENAPI_FILE}.tmp" "$OPENAPI_FILE"

# A schema that holds itself (Recording.parent) must reach itself through a pointer, or Go
# rejects it as an invalid recursive type. oapi-codegen made that pointer on its own while
# kin-openapi reported the cycle, which v0.149 no longer does under prefer-skip-optional-pointer,
# so it is asked for here: every property that $refs its own schema directly stays a pointer.
# A self-reference through an array (NavigationItem.menu_items) is a slice, already indirect.
jq '
  (.components.schemas // {}) |= with_entries(
    .key as $name
    | if .value.properties then
        .value.properties |= with_entries(
          if .value["$ref"]? == "#/components/schemas/\($name)" then
            .value += {"x-go-type-skip-optional-pointer": false}
          else . end
        )
      else . end
  )
' "$OPENAPI_FILE" > "${OPENAPI_FILE}.tmp" && mv "${OPENAPI_FILE}.tmp" "$OPENAPI_FILE"

# Pass 2: Optional booleans and timestamps in request schemas → pointers
# Without this, Go's JSON encoder sends zero-valued time.Time as "0001-01-01T00:00:00Z"
# and false booleans even when the caller didn't set them — `omitempty` does not omit a
# struct or a false bool. That is how a partial update (e.g. stopping a time track by
# sending only ends_at) ends up rewriting starts_at on the server.
#
# Applies to every component schema reachable by $ref from a request body
# (RequestContent, nested *Payload, and anything they reference), for every property
# with a date-time or date format, plus booleans.
# Smithy always emits request bodies as $ref to a component schema, so inline
# requestBody schemas do not occur here and are not walked.
jq '
  def refname: sub("^#/components/schemas/"; "");
  . as $root
  | [ .paths[] | .[] | objects | .requestBody? // empty | .. | .["$ref"]? // empty | refname ] | unique as $seeds
  | def expand($set):
      ($set + [ $set[] | $root.components.schemas[.] | .. | .["$ref"]? // empty | refname ] | unique) as $n
      | if ($n | length) == ($set | length) then $set else expand($n) end;
    expand($seeds) as $request_schemas
  | $root
  | (.components.schemas // {}) |= with_entries(
      if (.key as $k | $request_schemas | index($k)) then
        .value |= (
          if .properties then
            .properties |= with_entries(
              if .value.type == "boolean" then
                .value += {"x-go-type-skip-optional-pointer": false}
              elif (.value.type == "string" and (.value.format == "date-time" or .value.format == "date")) then
                .value += {"x-go-type-skip-optional-pointer": false}
              else .
              end
            )
          else .
          end
        )
      else .
      end
    )
' "$OPENAPI_FILE" > "${OPENAPI_FILE}.tmp" && mv "${OPENAPI_FILE}.tmp" "$OPENAPI_FILE"

# Pass 3: Optional query parameters → pointers
# oapi-codegen emits every non-pointer query field unconditionally, so an optional
# param the caller did not set still goes on the wire as its zero value: page=,
# limit=0, folder_id=0, confirm_destroy=. The last two are not harmless (unfile from
# folder 0; skip the shared-topic trash confirmation). Pointers are omitted when nil.
jq '
  .paths |= with_entries(
    .value |= with_entries(
      if (.key | test("^(get|post|put|patch|delete)$")) and (((.value.parameters // []) | length) > 0) then
        .value.parameters |= map(
          if .in == "query" and ((.required // false) | not) then
            .schema += {"x-go-type-skip-optional-pointer": false}
          else .
          end
        )
      else .
      end
    )
  )
' "$OPENAPI_FILE" > "${OPENAPI_FILE}.tmp" && mv "${OPENAPI_FILE}.tmp" "$OPENAPI_FILE"

# Pass 4: Optional object references in request schemas → pointers
# A value-typed struct field is never omitted by omitempty, so an optional nested
# object the caller left unset still goes on the wire as {} — for
# CreateReplyRequestContent.entry that is {"addressed":{}}, which the server reads as
# an explicit empty recipient list and drops reply-all. Same request-reachable set as
# pass 2; only non-required properties whose schema is a bare $ref to an object.
jq '
  def refname: sub("^#/components/schemas/"; "");
  . as $root
  | [ .paths[] | .[] | objects | .requestBody? // empty | .. | .["$ref"]? // empty | refname ] | unique as $seeds
  | def expand($set):
      ($set + [ $set[] | $root.components.schemas[.] | .. | .["$ref"]? // empty | refname ] | unique) as $n
      | if ($n | length) == ($set | length) then $set else expand($n) end;
    expand($seeds) as $request_schemas
  | $root
  | (.components.schemas // {}) |= with_entries(
      if (.key as $k | $request_schemas | index($k)) then
        .value |= (
          if .properties then
            (.required // []) as $req
            | .properties |= with_entries(
                if (.value["$ref"]? // "" | test("^#/components/schemas/"))
                   and ((.key as $p | $req | index($p)) | not)
                   and (($root.components.schemas[(.value["$ref"] | refname)].type // "object") == "object")
                then
                  .value += {"x-go-type-skip-optional-pointer": false}
                else .
                end
              )
          else .
          end
        )
      else .
      end
    )
' "$OPENAPI_FILE" > "${OPENAPI_FILE}.tmp" && mv "${OPENAPI_FILE}.tmp" "$OPENAPI_FILE"

# Pass 5: Optional timestamps everywhere → omitzero
# Pass 2 keeps a zero time out of a request by making it a pointer, but a response shape is
# read rather than sent, so its fields stay values for ergonomics — and marshalling one
# back out then reports a time nobody set. `omitempty` does not omit a struct, so an
# ongoing time track serializes "ends_at":"0001-01-01T00:00:00Z" and an incomplete todo
# serializes a completed_at, which reads as finished. `omitzero` (Go 1.24+) omits the zero
# time without changing the field's type, so reading r.EndsAt still works. Applies to every
# non-required property pass 1 typed as a time or a date; on the request pointers from
# pass 2 it is a no-op, a nil pointer being zero either way.
jq '
  (.components.schemas // {}) |= with_entries(
    .value |= (
      if .properties then
        (.required // []) as $req
        | .properties |= with_entries(
            if ((.value["x-go-type"]? // "") | test("^(time\\.Time|types\\.Date)$"))
               and ((.key as $p | $req | index($p)) | not)
            then
              .value += {"x-omitzero": true}
            else .
            end
          )
      else .
      end
    )
  )
' "$OPENAPI_FILE" > "${OPENAPI_FILE}.tmp" && mv "${OPENAPI_FILE}.tmp" "$OPENAPI_FILE"

# A @heyNullable member that names another schema reaches the document as a bare $ref:
# Smithy drops the member's extension along with its other member traits. The model says
# which members they are, so each gets x-hey-nullable back here. An operation's output
# structure is its <Operation>ResponseContent in the document, so its members are found there.
MODEL_FILE="$(dirname "$0")/../spec/build/smithy/source/model/model.json"
jq --slurpfile model "$MODEL_FILE" '
  ( [ $model[0].shapes | to_entries[] | select(.value.type == "operation" and .value.output != null)
      | { key: .value.output.target, value: ((.key | split("#")[1]) + "ResponseContent") } ]
    | from_entries ) as $outputs
  | [ $model[0].shapes | to_entries[] | select(.value.type == "structure")
    | ($outputs[.key] // (.key | split("#")[1])) as $schema
    | .value.members // {} | to_entries[]
    | select(.value.traits["hey.traits#heyNullable"] != null)
    | [$schema, .key] ] as $nullable
  | reduce $nullable[] as [$schema, $member] (.;
      if .components.schemas[$schema].properties[$member] then
        .components.schemas[$schema].properties[$member]["x-hey-nullable"] //= {}
        # Pass 1 ran before this mark was back, so a null object is asked for as a pointer
        # here, or Go reads it as a zero struct. A null enum keeps its value type: its empty
        # string already says unknown.
        | (.components.schemas[$schema].properties[$member]["$ref"] // "" | ltrimstr("#/components/schemas/")) as $target
        | if $target != "" and .components.schemas[$target].type == "object" then
            .components.schemas[$schema].properties[$member]["x-go-type-skip-optional-pointer"] = false
          else . end
      else . end
    )
' "$OPENAPI_FILE" > "${OPENAPI_FILE}.tmp" && mv "${OPENAPI_FILE}.tmp" "$OPENAPI_FILE"

# Last, since the passes above read a member's type as a string: the document says OpenAPI
# 3.1, where only the schema itself admits null. A nullable scalar's type becomes
# [T, "null"], and a nullable $ref becomes anyOf [$ref, {"type": "null"}], its description
# kept beside it.
jq '
  (.components.schemas // {}) |= with_entries(
    .value |= (
      if .properties then
        .properties |= with_entries(
          if .value["x-hey-nullable"] == null then .
          elif (.value.type | type) == "string" then
            .value.type = [.value.type, "null"]
          elif .value["$ref"] then
            .value |= ({anyOf: [{"$ref": .["$ref"]}, {type: "null"}]} + del(.["$ref"]))
          else .
          end
        )
      else .
      end
    )
  )
' "$OPENAPI_FILE" > "${OPENAPI_FILE}.tmp" && mv "${OPENAPI_FILE}.tmp" "$OPENAPI_FILE"

# Self-referential types are fixed via post-codegen sed in go/Makefile.

echo "Enhanced $OPENAPI_FILE with Go type annotations"
