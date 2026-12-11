import Foundation

/// An entry-and-content convenience on top of the generated surface.
extension ClipsService {
    /// Clips a piece of an entry, so it can be found again without the thread, and returns the
    /// clip. The generated ``create(body:)`` takes the same request as a body.
    @discardableResult
    public func create(entryId: Int, content: String) async throws -> Clip {
        try await create(body: CreateClipRequestContent(clip: ClipParams(entryId: entryId, content: content)))
    }
}
