import Foundation
import XCTest

@testable import Hey

final class ClipsServiceTests: XCTestCase {
    func testAClipIsSavedAndThrownAwayInJSON() async throws {
        let created = status(
            201, #"{"id":7,"content":"<div>The part worth keeping.</div>","entry_id":4471829,"topic":{"id":41,"name":"Kitchen"}}"#,
            [("Content-Type", "application/json")])
        let hey = mockHey(created, status(204))
        let log = OperationLog()
        let client = try hey.client(hooks: log)
        let clip = try await client.clips.create(entryId: 4471829, content: "<div>The part worth keeping.</div>")
        try await client.clips.delete(clipId: 7)
        XCTAssertEqual(clip.id, 7)
        XCTAssertEqual(hey.requests[0].method, "POST")
        XCTAssertEqual(hey.requests[0].path, "/clips.json")
        let sent = try JSONSerialization.jsonObject(with: Data(hey.requests[0].body.utf8)) as? [String: [String: Any]]
        XCTAssertEqual(sent?["clip"]?["entry_id"] as? Int, 4471829)
        XCTAssertEqual(sent?["clip"]?["content"] as? String, "<div>The part worth keeping.</div>")
        XCTAssertEqual(hey.requests[1].method, "DELETE")
        XCTAssertEqual(hey.requests[1].path, "/clips/7.json")
        XCTAssertEqual(log.started, ["Clips.CreateClip:clip:true:nil", "Clips.DeleteClip:clip:true:7"])
    }
}
