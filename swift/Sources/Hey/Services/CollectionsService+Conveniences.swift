import Foundation

/// What a new collection is made of.
public struct CreateCollectionParams: Sendable, Equatable {
    /// What the collection is called.
    public var name: String
    /// The blurb shown under the name.
    public var summary: String?
    /// The account that owns it. Nil leaves HEY to pick your first.
    public var accountId: Int?

    public init(name: String, summary: String? = nil, accountId: Int? = nil) {
        self.name = name
        self.summary = summary
        self.accountId = accountId
    }
}

/// What an edit changes about a collection. A field left nil is left off the wire, and HEY leaves
/// what a request does not name alone.
public struct UpdateCollectionParams: Sendable, Equatable {
    /// A new name. An empty name is left off the wire like a nil one: HEY would keep a collection
    /// with no name, which nothing in HEY makes.
    public var name: String?
    /// A new blurb under the name. An empty one clears it.
    public var summary: String?

    public init(name: String? = nil, summary: String? = nil) {
        self.name = name
        self.summary = summary
    }
}

/// Parameter conveniences on top of the generated surface.
extension CollectionsService {
    /// Makes a collection and returns it. The generated ``create(body:)`` takes the same request as
    /// a body.
    @discardableResult
    public func create(params: CreateCollectionParams) async throws -> HeyCollection {
        let body = CreateCollectionRequestContent(
            collection: CollectionParams(name: params.name, summary: present(params.summary)),
            accountId: params.accountId)
        return try await create(body: body)
    }

    /// Renames a collection or changes or clears its summary. The generated
    /// ``update(collectionId:body:)`` takes the same request as a body.
    public func updateCollection(collectionId: Int, params: UpdateCollectionParams) async throws {
        let body = UpdateCollectionRequestContent(
            collection: CollectionPayload(name: present(params.name), summary: params.summary))
        try await update(collectionId: collectionId, body: body)
    }

    /// Files a topic into a collection. The generated ``createTopicCollecting(topicId:collectionId:)``
    /// is the same call.
    public func addTopic(topicId: Int, collectionId: Int) async throws {
        try await createTopicCollecting(topicId: topicId, collectionId: collectionId)
    }

    /// Takes a topic back out of a collection. A shadowed topic is left alone. The generated
    /// ``deleteTopicCollecting(topicId:collectionId:)`` is the same call.
    public func removeTopic(topicId: Int, collectionId: Int) async throws {
        try await deleteTopicCollecting(topicId: topicId, collectionId: collectionId)
    }
}

/// An empty string is no value, and is left off the wire like a nil one — the omission is what
/// tells HEY to leave the field as it is. Only a create's summary and an edit's name read `""` this
/// way; an edit's summary sends it, which clears it.
private func present(_ value: String?) -> String? {
    guard let value, !value.isEmpty else { return nil }
    return value
}
