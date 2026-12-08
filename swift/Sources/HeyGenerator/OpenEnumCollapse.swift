/// The document with every component open enum read back as one enum.
///
/// openapi.json writes an open enum as `anyOf: [{type, enum}, {type}]` beside
/// `x-hey-open-enum: true`, the form generators outside this repo decode a new value with. This
/// generator reads the document through this collapse, so what it emits does not depend on which
/// form the document uses. Ported from basecamp-sdk's OpenEnumCollapse.swift; the contract every
/// generator's collapse meets is spec/open-enum-collapse.json, and scripts/collapse-open-enums is
/// Go's.
///
/// The generator's `JSON` keeps member order and tells a JSON `true` from a `1` or a `"true"`,
/// so the marker is the boolean `true` and nothing else, and the collapsed schema is written in
/// the contract's order: `type`, then the schema's other members as they were, then `enum`, then
/// the marker.
let openEnumMarker = "x-hey-open-enum"

func collapseOpenEnums(_ document: JSON) throws -> JSON {
    guard case let .object(members) = document,
          let componentsIndex = members.firstIndex(where: { $0.0 == "components" }),
          case let .object(components) = members[componentsIndex].1,
          let schemasIndex = components.firstIndex(where: { $0.0 == "schemas" }),
          case let .object(schemas) = components[schemasIndex].1
    else { return document }
    var collapsedSchemas: [(String, JSON)] = []
    for (name, schema) in schemas {
        collapsedSchemas.append((name, try collapseOpenEnum(name: name, schema)))
    }
    var newComponents = components
    newComponents[schemasIndex].1 = .object(collapsedSchemas)
    var newMembers = members
    newMembers[componentsIndex].1 = .object(newComponents)
    return .object(newMembers)
}

/// One schema collapsed, or the schema as it was when it is not an open-enum wrapper. A wrapper
/// not marked open, a marked wrapper of any other shape, or one with a `type` or `enum` beside
/// it is refused, naming the schema: each is a model the generator would otherwise read wrongly.
func collapseOpenEnum(name: String, _ schema: JSON) throws -> JSON {
    guard case let .object(members) = schema else { return schema }
    guard schema[openEnumMarker] == .bool(true) else {
        if isOpenEnumWrapper(schema["anyOf"]) {
            throw GeneratorError("\(name): anyOf [enum, string] without \(openEnumMarker): true")
        }
        return schema
    }
    guard let anyOf = schema["anyOf"] else { return schema }
    guard schema["enum"] == nil, schema["type"] == nil, isOpenEnumWrapper(anyOf),
          let known = anyOf.array?.first, let type = known["type"], let values = known["enum"]
    else {
        throw GeneratorError(
            "\(name): \(openEnumMarker) wrapper must be exactly anyOf [{type, enum}, {type}] of one type, with no type or enum beside it")
    }
    let rest = members.filter { $0.0 != "anyOf" && $0.0 != openEnumMarker }
    return .object([("type", type)] + rest + [("enum", values), (openEnumMarker, .bool(true))])
}

private func isOpenEnumWrapper(_ anyOf: JSON?) -> Bool {
    guard let branches = anyOf?.array, branches.count == 2,
          let known = branches[0].object, let open = branches[1].object,
          case let .string(type)? = branches[0]["type"],
          let values = branches[0]["enum"]?.array, !values.isEmpty
    else { return false }
    return Set(known.map(\.0)) == ["type", "enum"] && known.count == 2
        && open.count == 1 && open[0].0 == "type" && branches[1]["type"] == .string(type)
}
