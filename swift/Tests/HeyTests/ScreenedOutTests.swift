import Foundation
import XCTest

@testable import Hey

final class ScreenedOutTests: XCTestCase {
    private let firstPage = #"{"title":"Screened Out","topics":[{"id":981,"name":"Quarterly planning"}]}"#

    func testScreenedOutIsReadAPageAtATimeWithItsTotal() async throws {
        let hey = mockHey(
            ok(firstPage, [("Link", #"</contacts/denied.json?page=2%3Aafter-981>; rel="next""#), ("X-Total-Count", "47")]),
            ok(#"{"title":"Screened Out","topics":[]}"#, [("X-Total-Count", "47")]))
        let client = try hey.client()

        let first = try await client.contacts.getScreenedOutTopics()
        XCTAssertEqual(hey.requests[0].method, "GET")
        XCTAssertEqual(hey.requests[0].path, "/contacts/denied.json")
        XCTAssertEqual(first.value.title, "Screened Out")
        XCTAssertEqual(first.value.topics?.map(\.id), [981])
        XCTAssertEqual(first.nextPage, "2:after-981")
        XCTAssertEqual(first.totalCount, 47)

        let last = try await client.contacts.getScreenedOutTopics(options: GetScreenedOutTopicsOptions(page: first.nextPage))
        XCTAssertEqual(hey.requests[1].query("page"), "2:after-981")
        XCTAssertEqual(last.value.topics?.count, 0)
        XCTAssertNil(last.nextPage)
    }

    func testErasingScreenedOutIsOneDeleteHeyAnswersWithNoContent() async throws {
        let hey = mockHey(status(204))
        try await hey.client().contacts.eraseScreenedOut()
        XCTAssertEqual(hey.requests[0].method, "DELETE")
        XCTAssertEqual(hey.requests[0].path, "/contacts/denied.json")
    }
}
