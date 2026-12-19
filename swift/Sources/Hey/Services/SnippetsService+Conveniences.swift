import Foundation

/// Name-and-content conveniences on top of the generated surface.
extension SnippetsService {
    /// Saves a snippet and returns it. The generated ``create(body:)`` takes the same request as a
    /// body.
    @discardableResult
    public func create(name: String, content: String) async throws -> Snippet {
        try await create(body: CreateSnippetRequestContent(snippet: SnippetParams(name: name, content: content)))
    }

    /// Edits a snippet. A field left nil is left off the wire, and so left as it was; empty
    /// `content` clears it. An empty `name` is left off like a nil one, since HEY would save a blank
    /// one as "Snippet". The generated ``update(snippetId:body:)`` takes the same request as a body.
    public func update(snippetId: Int, name: String? = nil, content: String? = nil) async throws {
        let snippet = OptionalSnippetParams(name: name?.isEmpty == false ? name : nil, content: content)
        try await update(snippetId: snippetId, body: UpdateSnippetRequestContent(snippet: snippet))
    }
}
