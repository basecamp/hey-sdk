# token-scope-snapshot.rb — run inside haystack by scripts/generate-token-scope-snapshot:
#
#   bin/rails runner /path/to/hey-sdk/scripts/token-scope-snapshot.rb OUTPUT SHA DATE
#
# Writes what a scoped OAuth token needs for every JSON-capable route, read from the
# controllers' own class attributes (Authenticate::TokenScopes) rather than their source,
# so a declaration that is inherited, made by a concern or an initializer, or made in a
# loop counts like any other:
#
#   permit_token_scope "write", only: :update, since: Oauth::Scope::WRITE_WIDENED_AT
#     -> permits: [{ scopes: ["write"], since: "2026-11-12T00:00:00Z" }]
#   permit_token_scope "send", only: :create, with: "read"
#     -> permits: [{ scopes: ["send", "read"] }]
#   require_token_scope "send", only: :create, if: :delivering_mail?
#     -> requires: [{ scope: "send", when: "delivering_mail" }]
#
# The declarations are written as declared. Applying the rules that compose them (a
# state-changing request counts only write-capable declarations; none left, or none at
# all, means only a session-equivalent `full` token reaches the action) is
# scripts/drift-check-token-scopes's job, so the rules live in one place.
#
# `authenticated` says whether the action asks for a session (:require_session runs), and
# `enforced` whether :enforce_token_scope runs for it: "always", "never", or
# "conditional" when a callback condition other than only:/except: decides, which this
# cannot evaluate.
#
# Routes are filtered and keyed as scripts/generate-route-snapshot writes them.

require "json"

output, sha, date = ARGV.fetch(0), ARGV.fetch(1), ARGV.fetch(2)

VERBS = %w[ GET POST PUT PATCH DELETE ].freeze

def convert_params(path)
  path.gsub(/:([A-Za-z0-9_]+)/, '{\1}')
end

def action_filter?(condition)
  condition.is_a?(AbstractController::Callbacks::ActionFilter)
end

def names_action?(condition, action)
  condition.instance_variable_get(:@actions).include?(action)
end

# Whether one before callback runs for an action, as ActiveSupport::Callbacks decides it:
# every :if holds and no :unless does. only:/except: arrive as ActionFilters, which are
# evaluated here; anything else is a runtime condition.
def callback_verdict(callback, action)
  ifs = callback.instance_variable_get(:@if)
  unlesses = callback.instance_variable_get(:@unless)

  if ifs.select { action_filter?(it) }.any? { !names_action?(it, action) } ||
     unlesses.select { action_filter?(it) }.any? { names_action?(it, action) }
    "never"
  elsif (ifs + unlesses).reject { action_filter?(it) }.any?
    "conditional"
  else
    "always"
  end
end

def callback_runs(controller, filter, action)
  verdicts = controller._process_action_callbacks \
    .select { |callback| callback.kind == :before && callback.filter == filter } \
    .map { |callback| callback_verdict(callback, action) }

  %w[ always conditional ].find { verdicts.include?(it) } || "never"
end

# A controller outside Authenticate (an engine's, an internal endpoint with its own
# credentials) asks for no session and so takes no token: authenticated "never".
def scope_info(controller, action)
  if controller.respond_to?(:permitted_token_scopes)
    declared_scope_info(controller, action)
  else
    { authenticated: "never", enforced: "never", permits: [], requires: [] }
  end
end

def declared_scope_info(controller, action)
  since = controller.token_scopes_permitted_since

  {
    authenticated: callback_runs(controller, :require_session, action),
    enforced: callback_runs(controller, :enforce_token_scope, action),
    permits: controller.permitted_token_scopes.fetch(action, []).map do |scopes|
      declared_since = since[[ action, scopes ]]
      { scopes: scopes }.merge(declared_since ? { since: declared_since.utc.iso8601 } : {})
    end,
    requires: controller.required_token_scopes.fetch(action, []).map do |scope, predicate|
      { scope: scope, when: predicate.to_s.delete_suffix("?") }
    end
  }
end

unservable = []

entries = Rails.application.routes.routes.flat_map do |route|
  spec = route.path.spec.to_s
  verbs = route.verb.to_s.split("|") & VERBS
  controller_name, action = route.defaults.values_at(:controller, :action)
  json_capable = spec.include?("(.:format)") || spec.include?(".json")

  if controller_name && action && verbs.any? && json_capable
    path = convert_params(spec.gsub("(.:format)", "").gsub("(.json)", ".json"))
    controller = "#{controller_name.camelize}Controller".safe_constantize

    if controller
      info = scope_info(controller, action)
      verbs.map { |verb| { method: verb, path: path }.merge(info) }
    else
      unservable << "#{verbs.join("|")} #{path} (#{controller_name}##{action})"
      []
    end
  else
    []
  end
end

# A route Rails defines but cannot serve (its controller is gone) is left out, said aloud:
# scripts/drift-check-token-scopes fails a modelled operation it cannot find here.
unservable.uniq.each { warn "Left out, no controller: #{it}" }

entries = entries.uniq { [ it[:method], it[:path] ] }.sort_by { [ it[:path], it[:method] ] }

# The taxonomy the routes' declarations are read against (Oauth::Scope): every scope, what
# each covers beyond itself, and the ones that can satisfy a state-changing request.
scopes = {
  known: Oauth::Scope::KNOWN_SCOPES,
  implications: Oauth::Scope::KNOWN_SCOPES.index_with { Oauth::Scope::IMPLICATIONS.fetch(it, []) },
  write_capable: Oauth::Scope::WRITE_CAPABLE_SCOPES
}

# One route to a line, so a change in haystack reads as a change to its routes' lines.
File.write output, <<~JSON
  {
    "source": "haystack",
    "sha": #{sha.to_json},
    "date": #{date.to_json},
    "scopes": #{scopes.to_json},
    "routes": [
  #{entries.map { "    #{it.to_json}" }.join(",\n")}
    ]
  }
JSON
puts "Wrote #{entries.size} routes to #{output}"
