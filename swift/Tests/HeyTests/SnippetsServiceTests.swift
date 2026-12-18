import Foundation
import XCTest

@testable import Hey

final class SnippetsServiceTests: XCTestCase {
    func testASnippetIsSavedEditedAndThrownAwayInJSON() async throws {
        let created = status(201, #"{"id":12,"name":"Sign-off","content":"Cheers, Jane","content_html":"<div>Cheers, Jane</div>"}"#, [("Content-Type", "application/json")])
        let hey = mockHey(created, status(204, nil, []), status(204, nil, []))
        let log = OperationLog()
        let client = try hey.client(hooks: log)
        let snippet = try await client.snippets.create(name: "Sign-off", content: "<div>Cheers, Jane</div>")
        try await client.snippets.update(snippetId: 12, name: "", content: "<div>Best, Jane</div>")
        try await client.snippets.delete(snippetId: 12)
        XCTAssertEqual(snippet.id, 12)
        XCTAssertEqual(hey.requests[0].method, "POST")
        XCTAssertEqual(hey.requests[0].path, "/snippets.json")
        XCTAssertEqual(json(hey.requests[0].body), ["snippet": ["name": "Sign-off", "content": "<div>Cheers, Jane</div>"]])
        XCTAssertEqual(hey.requests[1].method, "PATCH")
        XCTAssertEqual(hey.requests[1].path, "/snippets/12.json")
        XCTAssertEqual(json(hey.requests[1].body), ["snippet": ["content": "<div>Best, Jane</div>"]], "an empty field is left off the wire, and so left as it was")
        XCTAssertEqual(hey.requests[2].method, "DELETE")
        XCTAssertEqual(hey.requests[2].path, "/snippets/12.json")
        XCTAssertEqual(log.started, ["Snippets.CreateSnippet:snippet:true:nil", "Snippets.UpdateSnippet:snippet:true:12", "Snippets.DeleteSnippet:snippet:true:12"])
    }

    func testEmptyContentClearsItAndANilFieldIsLeftOffTheWire() async throws {
        let hey = mockHey(status(204, nil, []), status(204, nil, []))
        let client = try hey.client()
        try await client.snippets.update(snippetId: 12, content: "")
        try await client.snippets.update(snippetId: 12, name: "Sign-off")
        XCTAssertEqual(json(hey.requests[0].body), ["snippet": ["content": ""]], "empty content is sent, which clears it")
        XCTAssertEqual(json(hey.requests[1].body), ["snippet": ["name": "Sign-off"]], "a nil field is left off the wire, and so left as it was")
    }
}

private func json(_ body: String) -> [String: [String: String]] {
    (try? JSONDecoder().decode([String: [String: String]].self, from: Data(body.utf8))) ?? [:]
}
