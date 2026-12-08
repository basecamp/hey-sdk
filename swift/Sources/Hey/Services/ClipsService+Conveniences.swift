import Foundation

/// The writes on top of the generated surface (`list`). Clips have no JSON surface for writes —
/// a write answers with a Turbo Stream rather than a record — so both of them are browser form
/// posts.
extension ClipsService {
    /// Clips a piece of an entry, so it can be found again without the thread. HEY answers it with
    /// a 200 (a Turbo Stream), which is the success; it is asked for with `Accept: */*`, since a
    /// browser's `Accept` gets a 406 from an action that renders only a Turbo Stream. Any redirect
    /// (HEY's account guards send a write to an account page before it runs) is an API error
    /// carrying the status and request id, and is not followed.
    public func create(entryId: Int, content: String) async throws {
        var operation = client.form(.post, "/clips", success: .answersDocument())
        operation.accept = "*/*"
        operation.info = writeInfo(service: "Clips", operation: "CreateClip", resourceType: "clip", resourceId: entryId)
        operation.form([("clip[entry_id]", String(entryId)), ("clip[content]", content)])
        try await client.sendVoid(operation)
    }

    /// Throws a clip away. HEY answers it with a 200 (a Turbo Stream), which is the success; it is
    /// asked for with `Accept: */*`, since a browser's `Accept` gets a redirect to `/clips`
    /// instead. Any redirect (HEY's account guards send a write to an account page before it runs)
    /// is an API error carrying the status and request id, and is not followed.
    public func delete(clipId: Int) async throws {
        var operation = client.form(.delete, "/clips/\(clipId)", success: .answersDocument())
        operation.accept = "*/*"
        operation.info = writeInfo(service: "Clips", operation: "DeleteClip", resourceType: "clip", resourceId: clipId)
        try await client.sendVoid(operation)
    }
}
