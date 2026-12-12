/// Everything the emitters need, read once out of `openapi.json` and `behavior-model.json`.
struct Model {
    let apiVersion: String
    let schemas: [Schema]
    let services: [Service]

    static func build(openapi: JSON, behavior: JSON, naming: Naming) throws -> Model {
        guard let apiVersion = openapi["info"]?["version"]?.string else {
            throw GeneratorError("openapi.json has no info.version")
        }
        let schemas = try buildSchemas(openapi, naming)
        let services = try buildServices(openapi, behavior, naming)
        try checkReferences(schemas, services)
        try checkHtmlResponses(schemas, services)
        return Model(apiVersion: apiVersion, schemas: schemas, services: services)
    }
}

struct Schema {
    let name: String
    let description: String?
    let shape: Shape
}

enum Shape {
    case structure(fields: [Field], polymorphic: Polymorphic?)
    case alias(FieldType)
    /// An open enum (`x-hey-open-enum`): a value type over the wire string with a constant for
    /// each value the model names, in the model's order.
    case openEnum([OpenEnumValue])
}

/// A value an open enum names, and the constant it is held under.
struct OpenEnumValue: Equatable {
    let value: String
    let identifier: String
}

/// A schema with a discriminator: each variant is named by the model, and matched by every
/// value the model says HEY may send for it.
struct Polymorphic {
    struct Variant {
        let name: String
        let values: [String]
    }

    let discriminator: String
    let variants: [Variant]
}

struct Field {
    let wireName: String
    let description: String?
    let kind: FieldType
    let required: Bool
    /// The field names the type it belongs to, so it is optional whatever the model says.
    let recursive: Bool
    /// The field is the type it belongs to, not a collection of it, so a struct can only hold
    /// it through a box.
    let boxed: Bool
}

indirect enum FieldType: Equatable {
    case string
    case sensitiveString
    case dateTime
    case date
    case bool
    case int32
    case int64
    case double
    case json
    case named(String)
    case list(FieldType)
    case map(FieldType)

    /// The schema this type names, if it names one.
    var named: String? {
        switch self {
        case let .named(name): return name
        case let .list(inner), let .map(inner): return inner.named
        default: return nil
        }
    }
}

struct Service {
    let name: String
    /// The service in `PascalCase`, as its class and the hooks name it: `TimeTracks`, `OAuth`.
    let typeName: String
    let operations: [Operation]

    /// The class the service becomes: `TimeTracksService`.
    var className: String { typeName + "Service" }
}

struct Operation {
    let id: String
    /// The service in `snake_case`: `boxes`, `time_tracks`.
    let service: String
    /// The service in `PascalCase`: `Boxes`, `TimeTracks`, `OAuth`.
    let serviceTypeName: String
    let methodName: String
    let description: String?
    let httpMethod: String
    let path: String
    /// The tag the model files the operation under: `Boxes`, `Calendar Time Tracks`.
    let resource: String
    let resourceType: String
    let pathParams: [PathParam]
    let queryParams: [QueryParam]
    let body: String?
    let response: Response
    let idempotent: Bool
    let readonly: Bool
    let emptyOn: [Int]
    /// A 2xx whose body cannot be read or does not decode is an empty result (`x-hey-lenient-success`).
    let lenientSuccess: Bool
    /// Sent without the client's credentials, and a 401 is the answer (`x-hey-unsigned`).
    let unsigned: Bool
    /// A 3xx is the answer, never followed (`x-hey-no-redirect`).
    let noRedirect: Bool
    let pagination: Pagination
    let pageParameter: String?
    let retry: Retry
    /// The OAuth scopes a token needs to send it (`token_scope`); nil for an unsigned operation,
    /// which goes out with no token at all.
    let tokenScope: TokenScope?
}

/// The OAuth scopes the behaviour model says an operation needs: any one grant reaches it, and
/// each requirement adds a scope for a case its `when` names.
struct TokenScope {
    let anyOf: [ScopeGrant]
    let requires: [ScopeRequirement]
    /// The model's one-line account of the above, which the generated method's doc carries.
    let summary: String
}

struct ScopeGrant {
    let scopes: [String]
    let since: String?
}

struct ScopeRequirement {
    let scope: String
    let condition: String
}

struct PathParam {
    let wireName: String
    let kind: ParamKind
    let role: ParamRole
}

struct QueryParam {
    let wireName: String
    let kind: ParamKind
    let required: Bool
}

enum ParamKind: String { case string, bool, int32, int64 }

/// Where a path parameter sits: the last segment names the record itself, anything before it
/// a parent.
enum ParamRole: String { case parent, recording }

enum Response: Equatable {
    case empty
    case json(String)
    case html(String)

    var describe: String {
        switch self {
        case .empty: return "no body"
        case let .json(name): return "\(name) as JSON"
        case let .html(name): return "\(name) as HTML"
        }
    }
}

enum Pagination: String { case none, link, window }

struct Retry {
    let max: Int
    let baseDelayMs: Int
    let on: [Int]
}

private let schemaReference = "#/components/schemas/"

/// The representations the generator can emit a method for. Anything else fails generation.
private let representations = ["application/json", "text/html"]

private func buildSchemas(_ openapi: JSON, _ naming: Naming) throws -> [Schema] {
    guard let components = openapi["components"]?["schemas"]?.object else {
        throw GeneratorError("openapi.json has no components.schemas")
    }
    return try components.sorted { $0.0 < $1.0 }.map { schemaName, schema in
        let name = naming.type(for: schemaName)
        let shape: Shape
        if schema["enum"] != nil {
            shape = .openEnum(try openEnumValues(name, schema))
        } else if let properties = schema["properties"] {
            let required = Set(schema["required"]?.array?.compactMap(\.string) ?? [])
            guard let members = properties.object else {
                throw GeneratorError("\(name).properties is not an object")
            }
            let fields = try members.map { wireName, property in
                let kind = try fieldType(wireName, property, naming)
                return Field(
                    wireName: wireName,
                    description: property["description"]?.string,
                    kind: kind,
                    required: required.contains(wireName),
                    recursive: kind.named == name,
                    boxed: kind == .named(name)
                )
            }
            for field in fields {
                if let nested = nestedInstant(field.kind) {
                    throw GeneratorError(
                        "\(name).\(field.wireName): \(nested) holds instants in a collection, which a model's own coding cannot reach; only a member that is one instant is typed")
                }
            }
            shape = .structure(fields: fields, polymorphic: try polymorphic(schemaName, schema))
        } else {
            let kind = try fieldType(schemaName, schema, naming)
            if kind == .dateTime || nestedInstant(kind) != nil {
                throw GeneratorError(
                    "\(name): an alias of instants is decoded by the coder's date strategy, not by a model; declare the instant as a member")
            }
            shape = .alias(kind)
        }
        return Schema(name: name, description: schema["description"]?.string, shape: shape)
    }
}

private func polymorphic(_ name: String, _ schema: JSON) throws -> Polymorphic? {
    guard let extensionValue = schema["x-hey-polymorphic"],
          let discriminator = extensionValue["discriminator"]?.string,
          let variants = extensionValue["variants"]?.object?.map(\.0)
    else { return nil }
    let aliases = extensionValue["discriminatorValues"]
    // A value list for a variant the schema does not declare is a model error, as the
    // TypeScript generator treats it; an empty or missing list means the name alone, as the
    // Rust generator treats it. Neither becomes a check that can never be true.
    if let stray = aliases?.keys.first(where: { !variants.contains($0) }) {
        throw GeneratorError("\(name): discriminatorValues names \(stray), which is not a variant")
    }
    return Polymorphic(
        discriminator: discriminator,
        variants: variants.map { variant in
            let declared = aliases?[variant]?.array?.compactMap(\.string).filter { !$0.isEmpty } ?? []
            return Polymorphic.Variant(name: variant, values: declared.isEmpty ? [variant] : declared)
        }
    )
}

private func fieldType(_ name: String, _ property: JSON, _ naming: Naming) throws -> FieldType {
    if let named = nullableReference(property) {
        return try fieldType(name, named, naming)
    }
    if let reference = property["$ref"]?.string {
        return .named(naming.type(for: try referenceName(reference)))
    }
    if property["enum"] != nil {
        throw GeneratorError(
            "\(name): an inline enum has no type to name; declare it as a component schema with \(openEnumMarker): true")
    }
    let format = property["format"]?.string
    switch schemaType(property) {
    case "string":
        if property["x-hey-sensitive"] != nil { return .sensitiveString }
        // The declared format alone decides: a member named `starts_at` that the model types
        // as a day is a day, and one named `_at` with no format is a string.
        if format == "date-time" { return .dateTime }
        if format == "date" { return .date }
        return .string
    case "boolean":
        return .bool
    case "integer":
        return format == "int32" ? .int32 : .int64
    case "number":
        return .double
    case "array":
        return .list(try fieldType(name, property["items"] ?? .object([]), naming))
    case "object":
        if let additional = property["additionalProperties"] {
            return .map(try fieldType(name, additional, naming))
        }
        return .json
    case let other:
        throw GeneratorError("\(name): unsupported schema type \(other ?? "none")")
    }
}

/// The schema a nullable member names: OpenAPI 3.1 spells a nullable `$ref` as
/// `anyOf: [{"$ref": …}, {"type": "null"}]`. The member is generated as the schema it names,
/// as before the document said null.
private func nullableReference(_ property: JSON) -> JSON? {
    guard let branches = property["anyOf"]?.array, branches.count == 2,
          branches[0]["$ref"] != nil, branches[1]["type"]?.string == "null" else { return nil }
    return branches[0]
}

/// A schema's type, null aside: OpenAPI 3.1 spells a nullable scalar's type `[type, "null"]`.
private func schemaType(_ property: JSON) -> String? {
    if let types = property["type"]?.array {
        return types.compactMap(\.string).first { $0 != "null" }
    }
    return property["type"]?.string
}

/// A collection type that holds instants (`[Date]`, `[String: Date]`), named as Swift spells it,
/// or nil. A `Date` member is decoded by its model's own coding, whatever date strategy the
/// coder carries; one inside a collection would fall back to the coder's, so it is refused.
private func nestedInstant(_ kind: FieldType) -> String? {
    switch kind {
    case let .list(inner), let .map(inner):
        return containsInstant(inner) ? swiftType(kind) : nil
    default:
        return nil
    }
}

private func containsInstant(_ kind: FieldType) -> Bool {
    switch kind {
    case .dateTime: return true
    case let .list(inner), let .map(inner): return containsInstant(inner)
    default: return false
    }
}

/// Member names an open enum declares besides its constants: a constant spelled like one would
/// not compile, or would shadow it.
private let openEnumReservedMembers: Set<String> = [
    "allKnown", "rawValue", "description", "isKnown", "isUnknown", "hashValue", "init", "self", "Type", "Protocol",
]

/// The values of an open enum and their constants. Every enum is open: one without the marker,
/// with values that are not strings, with none, or whose values would name the same constant is
/// refused, since renaming one to dodge a collision would make a constant's name depend on what
/// else is in the list.
func openEnumValues(_ name: String, _ schema: JSON) throws -> [OpenEnumValue] {
    guard schema[openEnumMarker] == .bool(true) else {
        throw GeneratorError(
            "\(name): enum schema without \(openEnumMarker): true (a JSON boolean); every enum is open, and this generator emits no closed one")
    }
    guard schema["type"] == .string("string") else {
        throw GeneratorError("\(name): an open enum must be of type string")
    }
    guard let elements = schema["enum"]?.array, !elements.isEmpty else {
        throw GeneratorError("\(name): an open enum needs at least one value")
    }
    var seen: [String: String] = [:]
    var out: [OpenEnumValue] = []
    for element in elements {
        guard let value = element.string else { throw GeneratorError("\(name): an open enum's values must be strings") }
        let id = try enumCaseIdentifier(name, value)
        if openEnumReservedMembers.contains(id) {
            throw GeneratorError("\(name): value \"\(value)\" names the constant \(id), which the open enum declares itself")
        }
        if let other = seen[id] {
            throw GeneratorError("\(name): values \"\(other)\" and \"\(value)\" both name the constant \(id)")
        }
        seen[id] = value
        out.append(OpenEnumValue(value: value, identifier: id))
    }
    return out
}

/// The constant for an enum's wire value: the value split on every character that is not an
/// ASCII letter or digit, then lower camel case — `twenty_four_hour` is `twentyFourHour`,
/// `Calendar::Event` is `calendarEvent`. A leading digit gets a `_` prefix.
func enumCaseIdentifier(_ name: String, _ value: String) throws -> String {
    let parts = value.split { !($0.isASCII && ($0.isLetter || $0.isNumber)) }.map(String.init)
    guard let first = parts.first else {
        throw GeneratorError("\(name): value \"\(value)\" has no letters or digits to name a constant after")
    }
    let id = (first.first.map { $0.lowercased() + first.dropFirst() } ?? first)
        + parts.dropFirst().map { $0.prefix(1).uppercased() + $0.dropFirst() }.joined()
    return id.first?.isNumber == true ? "_" + id : id
}

private func buildServices(_ openapi: JSON, _ behavior: JSON, _ naming: Naming) throws -> [Service] {
    guard let paths = openapi["paths"]?.object else { throw GeneratorError("openapi.json has no paths") }
    guard let behaviors = behavior["operations"] else {
        throw GeneratorError("behavior-model.json has no operations")
    }
    var services: [String: [Operation]] = [:]

    for (path, item) in paths.sorted(by: { $0.0 < $1.0 }) {
        guard let methods = item.object else { throw GeneratorError("\(path) is not an object") }
        for (httpMethod, operation) in methods {
            switch httpMethod {
            case "get", "post", "put", "patch", "delete": break
            case "head", "options", "trace":
                throw GeneratorError("\(path) has a \(httpMethod) operation, which the generator does not emit")
            default: continue
            }
            guard let id = operation["operationId"]?.string else {
                throw GeneratorError("\(httpMethod) \(path) has no operationId")
            }
            guard let tag = operation["tags"]?.array?.first?.string else { throw GeneratorError("\(id) has no tag") }
            let service = naming.service(for: id, tag: tag)
            guard let semantics = behaviors[id] else {
                throw GeneratorError("\(id) is missing from behavior-model.json")
            }
            guard let readonly = semantics["readonly"]?.bool else {
                throw GeneratorError("\(id) has no readonly in behavior-model.json")
            }
            let unsigned = operation["x-hey-unsigned"] != nil
            services[service, default: []].append(Operation(
                id: id,
                service: service,
                serviceTypeName: naming.serviceTypeName(service),
                methodName: try naming.method(for: id, service: service),
                description: operation["description"]?.string,
                httpMethod: httpMethod.uppercased(),
                path: path,
                resource: tag,
                resourceType: try naming.resourceType(for: id, service: service),
                pathParams: try pathParams(operation, path),
                queryParams: try queryParams(operation),
                body: try body(id, operation, naming),
                response: try response(id, operation, naming),
                idempotent: idempotent(httpMethod, operation, semantics),
                readonly: readonly,
                emptyOn: statusCodes(operation["x-hey-empty-on"]?["statusCodes"]),
                lenientSuccess: operation["x-hey-lenient-success"] != nil,
                unsigned: unsigned,
                noRedirect: operation["x-hey-no-redirect"] != nil,
                pagination: try pagination(semantics),
                pageParameter: semantics["pagination"]?["pageParameter"]?.string,
                retry: retry(semantics),
                tokenScope: unsigned ? nil : try tokenScope(id, semantics)
            ))
        }
    }

    return try services.sorted { $0.key < $1.key }.map { name, operations in
        let sorted = operations.sorted { ($0.methodName, $0.id) < ($1.methodName, $1.id) }
        for (a, b) in zip(sorted, sorted.dropFirst()) where a.methodName == b.methodName {
            throw GeneratorError(
                "\(a.id) and \(b.id) both become \(naming.serviceTypeName(name))Service.\(a.methodName); add an [operation_methods] override to names.toml")
        }
        return Service(name: name, typeName: naming.serviceTypeName(name), operations: sorted)
    }
}

private func pathParams(_ operation: JSON, _ path: String) throws -> [PathParam] {
    var trimmed = path
    if trimmed.hasSuffix(".json") { trimmed.removeLast(5) }
    let lastSegment = trimmed.split(separator: "/", omittingEmptySubsequences: false).last.map(String.init) ?? ""
    return try parameters(operation, in: "path").map { parameter in
        guard let wireName = parameter["name"]?.string else {
            throw GeneratorError("a path parameter of \(path) has no name")
        }
        return PathParam(
            wireName: wireName,
            kind: try paramKind(parameter),
            role: lastSegment == "{\(wireName)}" ? .recording : .parent
        )
    }
}

private func queryParams(_ operation: JSON) throws -> [QueryParam] {
    try parameters(operation, in: "query").map { parameter in
        guard let wireName = parameter["name"]?.string else { throw GeneratorError("a query parameter has no name") }
        return QueryParam(wireName: wireName, kind: try paramKind(parameter), required: parameter["required"]?.bool ?? false)
    }
}

/// The transport sends the account filter; an argument would be a second way to.
private func parameters(_ operation: JSON, in location: String) -> [JSON] {
    (operation["parameters"]?.array ?? []).filter { $0["x-hey-account-scope"] == nil && $0["in"]?.string == location }
}

private func paramKind(_ parameter: JSON) throws -> ParamKind {
    let schema = parameter["schema"] ?? .object([])
    switch schema["type"]?.string {
    case "string": return .string
    case "boolean": return .bool
    case "integer": return schema["format"]?.string == "int32" ? .int32 : .int64
    case let other:
        throw GeneratorError("parameter \(parameter["name"]?.string ?? "?"): unsupported type \(other ?? "none")")
    }
}

/// The type an operation's request body is, or nil when it takes none. A body the generator
/// cannot send as the model describes it — in another representation, through a `$ref`
/// request body, or with a schema that is not a `$ref` — fails generation naming the
/// operation, rather than becoming a method that quietly sends nothing.
private func body(_ id: String, _ operation: JSON, _ naming: Naming) throws -> String? {
    guard let requestBody = operation["requestBody"] else { return nil }
    if requestBody["$ref"] != nil {
        throw GeneratorError("\(id) takes a $ref request body, which the generator does not resolve; write the body inline")
    }
    guard let content = requestBody["content"] else {
        throw GeneratorError("\(id) takes a request body with no content")
    }
    let mediaTypes = content.keys
    guard mediaTypes.count == 1, let mediaType = mediaTypes.first else {
        if mediaTypes.isEmpty { throw GeneratorError("\(id) takes a request body with no representation") }
        throw GeneratorError(
            "\(id) takes a request body in \(mediaTypes.count) representations (\(mediaTypes.joined(separator: ", "))); the generator sends one")
    }
    guard mediaType == "application/json" else {
        throw GeneratorError(
            "\(id) takes a \(mediaType) request body, which the generator has no representation for; it sends application/json")
    }
    guard let reference = content[mediaType]?["schema"]?["$ref"]?.string else {
        throw GeneratorError("\(id) takes a request body with a schema that is not a $ref to components.schemas")
    }
    return naming.type(for: try referenceName(reference))
}

private func response(_ id: String, _ operation: JSON, _ naming: Naming) throws -> Response {
    guard let responses = operation["responses"]?.object else { throw GeneratorError("\(id) has no responses") }
    var agreed: (String, Response)?
    for (status, response) in responses where status.hasPrefix("2") {
        let representation = try representationOf(id, status, response, naming)
        if let first = agreed {
            if first.1 != representation {
                throw GeneratorError(
                    "\(id) answers \(first.0) and \(status) differently (\(first.1.describe) and \(representation.describe)); the generator emits one representation per operation")
            }
        } else {
            agreed = (status, representation)
        }
    }
    guard let (_, representation) = agreed else { throw GeneratorError("\(id) has no 2xx response") }
    return representation
}

private func representationOf(_ id: String, _ status: String, _ response: JSON, _ naming: Naming) throws -> Response {
    if response["$ref"] != nil {
        throw GeneratorError(
            "\(id) answers \(status) through a $ref response, which the generator does not resolve; write the response inline")
    }
    guard let content = response["content"] else { return .empty }
    let mediaTypes = content.keys
    if mediaTypes.isEmpty { return .empty }
    guard mediaTypes.count == 1, let mediaType = mediaTypes.first else {
        throw GeneratorError(
            "\(id) answers \(status) in \(mediaTypes.count) representations (\(mediaTypes.joined(separator: ", "))); the generator emits one")
    }
    guard representations.contains(mediaType) else {
        throw GeneratorError(
            "\(id) answers \(status) as \(mediaType), which the generator has no representation for; it emits \(representations.joined(separator: " and "))")
    }
    guard let reference = content[mediaType]?["schema"]?["$ref"]?.string else {
        throw GeneratorError(
            "\(id) answers \(status) as \(mediaType) with a schema that is not a $ref to components.schemas")
    }
    let name = naming.type(for: try referenceName(reference))
    return mediaType == "text/html" ? .html(name) : .json(name)
}

/// Whether the route may be sent again after a failure: an explicit `x-hey-idempotent`
/// override first (UpdateMessage is a PUT that is not); otherwise what the behaviour model
/// says, as the TypeScript and Kotlin generators read it — a read, or an operation the Smithy
/// model calls idempotent, which is how a PATCH earns a resend — with the verb standing in
/// when the model says neither.
private func idempotent(_ httpMethod: String, _ operation: JSON, _ semantics: JSON) -> Bool {
    if let natural = operation["x-hey-idempotent"]?["natural"]?.bool { return natural }
    let readonly = semantics["readonly"]?.bool ?? false
    let modelled = semantics["idempotent"]?.bool ?? false
    return readonly || modelled || ["get", "head", "put", "delete"].contains(httpMethod)
}

private func pagination(_ semantics: JSON) throws -> Pagination {
    switch semantics["pagination"]?["style"]?.string {
    case nil: return .none
    case "link": return .link
    case "window": return .window
    case let other: throw GeneratorError("unsupported pagination style \(other ?? "")")
    }
}

private func retry(_ semantics: JSON) -> Retry {
    let retry = semantics["retry"] ?? .object([])
    return Retry(
        max: retry["max"]?.int ?? 0,
        baseDelayMs: retry["base_delay_ms"]?.int ?? 1000,
        on: statusCodes(retry["retry_on"])
    )
}

/// A signed operation's `token_scope`. One without it fails generation: a method whose doc
/// cannot say what token it takes, and a route that claims it needs none, would both mislead.
private func tokenScope(_ id: String, _ semantics: JSON) throws -> TokenScope {
    guard let scope = semantics["token_scope"] else {
        throw GeneratorError("\(id) is signed but has no token_scope in behavior-model.json")
    }
    guard let summary = scope["summary"]?.string, !summary.isEmpty, !summary.contains("\n") else {
        throw GeneratorError("\(id) has no one-line token_scope.summary in behavior-model.json")
    }
    guard let grants = scope["any_of"]?.array, !grants.isEmpty else {
        throw GeneratorError("\(id) has no token_scope.any_of in behavior-model.json")
    }
    let anyOf = try grants.map { grant -> ScopeGrant in
        guard let scopes = grant["scopes"]?.array?.compactMap(\.string), !scopes.isEmpty,
              scopes.count == grant["scopes"]?.array?.count else {
            throw GeneratorError("\(id) has a token_scope grant without a list of scopes")
        }
        if let since = grant["since"], since.string == nil {
            throw GeneratorError("\(id) has a token_scope grant whose since is not a string")
        }
        return ScopeGrant(scopes: scopes, since: grant["since"]?.string)
    }
    let requires = try (scope["requires"]?.array ?? []).map { requirement -> ScopeRequirement in
        guard let name = requirement["scope"]?.string, let condition = requirement["when"]?.string else {
            throw GeneratorError("\(id) has a token_scope requirement without a scope and a when")
        }
        return ScopeRequirement(scope: name, condition: condition)
    }
    return TokenScope(anyOf: anyOf, requires: requires, summary: summary)
}

private func statusCodes(_ codes: JSON?) -> [Int] {
    (codes?.array ?? []).compactMap(\.int).filter { (100...999).contains($0) }
}

/// The schema a `$ref` names. Only a reference into this document's own schemas can become a
/// type.
private func referenceName(_ reference: String) throws -> String {
    guard reference.hasPrefix(schemaReference) else {
        throw GeneratorError("$ref \(reference) does not point into \(schemaReference); the generator resolves nothing else")
    }
    let name = String(reference.dropFirst(schemaReference.count))
    guard !name.isEmpty, !name.contains("/") else {
        throw GeneratorError("$ref \(reference) does not point into \(schemaReference); the generator resolves nothing else")
    }
    return name
}

private func checkReferences(_ schemas: [Schema], _ services: [Service]) throws {
    let known = Set(schemas.map(\.name))
    for schema in schemas {
        let mentioned: [FieldType]
        switch schema.shape {
        case let .structure(fields, _): mentioned = fields.map(\.kind)
        case let .alias(kind): mentioned = [kind]
        case .openEnum: mentioned = []
        }
        for kind in mentioned {
            if let name = kind.named, !known.contains(name) {
                throw GeneratorError("\(schema.name) refers to \(name), which is not in components.schemas")
            }
        }
    }
    for operation in services.flatMap(\.operations) {
        var mentioned: [String] = []
        if let body = operation.body { mentioned.append(body) }
        switch operation.response {
        case .empty: break
        case let .json(name), let .html(name): mentioned.append(name)
        }
        for name in mentioned where !known.contains(name) {
            throw GeneratorError("\(operation.id) refers to \(name), which is not in components.schemas")
        }
    }
}

/// A page is handed back as the `String` it arrived as, so the schema an HTML response names
/// has to be a string alias.
private func checkHtmlResponses(_ schemas: [Schema], _ services: [Service]) throws {
    for operation in services.flatMap(\.operations) {
        guard case let .html(name) = operation.response else { continue }
        if !resolvesToString(schemas, name) {
            throw GeneratorError(
                "\(operation.id) answers text/html as \(name), which is not a string schema; an HTML page is handed back as a String")
        }
    }
}

private func resolvesToString(_ schemas: [Schema], _ name: String) -> Bool {
    var current = name
    for _ in 0...schemas.count {
        guard let shape = schemas.first(where: { $0.name == current })?.shape else { return false }
        switch shape {
        case .alias(.string): return true
        case let .alias(.named(next)): current = next
        default: return false
        }
    }
    return false
}
