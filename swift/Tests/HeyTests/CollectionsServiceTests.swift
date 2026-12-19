import Foundation
import XCTest

@testable import Hey

final class CollectionsServiceTests: XCTestCase {
    func testACollectionIsMadeWithWhatItWasGivenAndAnswered() async throws {
        let json = [("Content-Type", "application/json")]
        let hey = mockHey(status(201, #"{"id":12,"name":"Reading"}"#, json), status(201, #"{"id":13,"name":"Reading"}"#, json))
        let log = OperationLog()
        let client = try hey.client(hooks: log)
        let collection = try await client.collections.create(params: CreateCollectionParams(name: "Reading", summary: "Long reads for the weekend", accountId: 77))
        try await client.collections.create(params: CreateCollectionParams(name: "Reading", summary: ""))
        XCTAssertEqual(collection.id, 12)
        let request = hey.requests[0]
        XCTAssertEqual(request.method, "POST")
        XCTAssertEqual(request.path, "/collections.json")
        let sent = try JSONSerialization.jsonObject(with: Data(request.body.utf8)) as? [String: Any]
        XCTAssertEqual(sent?["account_id"] as? Int, 77)
        XCTAssertEqual((sent?["collection"] as? [String: String]), ["name": "Reading", "summary": "Long reads for the weekend"])
        let bare = try JSONSerialization.jsonObject(with: Data(hey.requests[1].body.utf8)) as? [String: Any]
        XCTAssertEqual(bare?.keys.sorted(), ["collection"], "no account is left off the wire")
        XCTAssertEqual((bare?["collection"] as? [String: String]), ["name": "Reading"], "an empty summary is left off the wire")
        XCTAssertEqual(log.started[0], "Collections.CreateCollection:collection:true:nil")
    }

    func testARevisionSendsOnlyWhatItNamesAsTheGeneratedUpdateDoes() async throws {
        let hey = mockHey(ok(""), ok(""))
        let client = try hey.client()
        try await client.collections.updateCollection(collectionId: 5, params: UpdateCollectionParams(name: "Renamed", summary: ""))
        try await client.collections.updateCollection(collectionId: 5, params: UpdateCollectionParams(name: ""))
        XCTAssertEqual(hey.requests.count, 2)
        let request = hey.requests[0]
        XCTAssertEqual(request.path, "/collections/5.json")
        let collection = try XCTUnwrap(try jsonObject(request.body)["collection"] as? [String: Any])
        XCTAssertEqual(collection["name"] as? String, "Renamed")
        XCTAssertEqual(collection["summary"] as? String, "", "an empty summary is sent, which clears it")
        let unnamed = try XCTUnwrap(try jsonObject(hey.requests[1].body)["collection"] as? [String: Any])
        XCTAssertTrue(unnamed.isEmpty, "an empty name and a nil summary are left off the wire, and so left as they were")
    }

    func testACollectionIsDeletedByItsPath() async throws {
        let hey = mockHey(status(204))
        let log = OperationLog()
        try await hey.client(hooks: log).collections.delete(collectionId: 55)
        XCTAssertEqual(hey.requests.count, 1)
        XCTAssertEqual(hey.requests[0].method, "DELETE")
        XCTAssertEqual(hey.requests[0].path, "/collections/55.json")
        XCTAssertEqual(hey.requests[0].body, "")
        XCTAssertEqual(log.started, ["Collections.DeleteCollection:collection:true:55"])
    }

    func testATopicIsFiledIntoAndTakenOutOfACollectionByTheQuery() async throws {
        let hey = mockHey(status(204), status(204))
        let log = OperationLog()
        let client = try hey.client(hooks: log)
        try await client.collections.addTopic(topicId: 4471829, collectionId: 5)
        try await client.collections.removeTopic(topicId: 4471829, collectionId: 5)
        XCTAssertEqual(hey.requests[0].method, "POST")
        XCTAssertEqual(hey.requests[0].path, "/topics/4471829/collecting.json")
        XCTAssertEqual(hey.requests[0].query("collection_id"), "5")
        XCTAssertEqual(hey.requests[1].method, "DELETE")
        XCTAssertEqual(hey.requests[1].path, "/topics/4471829/collecting.json")
        XCTAssertEqual(hey.requests[1].query("collection_id"), "5")
        XCTAssertEqual(log.started, [
            "Collections.CreateTopicCollecting:collecting:true:4471829",
            "Collections.DeleteTopicCollecting:collecting:true:4471829",
        ])
    }
}
