import Foundation
import XCTest

@testable import Hey

final class WorldTests: XCTestCase {
    private let csv = "email_address\njane.dawson@example.com\n"

    func testPublishingAddressesTheWorldAndAnswersThePostToken() async throws {
        let hey = mockHey(ok(identityJSON), status(302, nil, [("Location", "/world/posts/a1b2c3d4")]))
        let log = OperationLog()
        let token = try await hey.client(hooks: log).world.publish(subject: "On writing less", content: "<div>Fewer words, more meaning.</div>")
        XCTAssertEqual(token, "a1b2c3d4")
        let request = hey.requests[1]
        XCTAssertEqual(request.method, "POST")
        XCTAssertEqual(request.path, "/messages")
        XCTAssertEqual(request.header("Accept"), browserAcceptHeader)
        XCTAssertEqual(fields(request.body), [
            "acting_sender_id=100",
            "message[subject]=On writing less",
            "message[content]=<div>Fewer words, more meaning.</div>",
            "entry[addressed][directly]=\(WorldService.worldAddress)",
            "entry[status]=active",
        ])
        XCTAssertEqual(log.started.last, "World.PublishWorldPost:world_post:true:nil")
    }

    func testTheSenderReadAndThePostAreOnePublishOperation() async throws {
        let hey = mockHey(ok(identityJSON), status(302, nil, [("Location", "/world/posts/a1b2c3d4")]))
        let transcript = Transcript()
        _ = try await hey.client(hooks: transcript).world.publish(subject: "On writing less", content: "<div>Fewer words.</div>")
        XCTAssertEqual(transcript.log, [
            "start:World.PublishWorldPost:world_post:true:nil",
            "request:GET:1", "response:200:nil",
            "request:POST:1", "response:302:nil",
            "end:PublishWorldPost:nil",
        ], "the identity read is quiet inside the publish, so the hooks hear one operation")
    }

    func testAFailedSenderLookupEndsThePublishWithThatFailure() async throws {
        let hey = mockHey(status(404, #"{"error":"gone"}"#))
        let transcript = Transcript()
        await assertThrows(
            HeyError.codeNotFound, try await hey.client(hooks: transcript).world.publish(subject: "On writing less", content: "<div>Fewer words.</div>"))
        XCTAssertEqual(transcript.log, [
            "start:World.PublishWorldPost:world_post:true:nil",
            "request:GET:1", "response:404:not_found",
            "end:PublishWorldPost:not_found",
        ])
        XCTAssertEqual(hey.requests.count, 1, "nothing is posted without a sender")
    }

    func testAMessageThatDidNotBecomeAPostSaysWhereItLanded() async throws {
        let hey = mockHey(ok(identityJSON), status(302, nil, [("Location", "/topics/4471829?expanded_draft=5"), ("X-Request-Id", "req-landed")]))
        let log = OperationLog()
        let refused = await assertThrows(
            HeyError.codeAPI, try await hey.client(hooks: log).world.publish(subject: "On writing less", content: "<div>Fewer words.</div>"))
        XCTAssertEqual(refused?.httpStatus, 302)
        XCTAssertEqual(refused?.requestId, "req-landed")
        XCTAssertEqual(refused?.message, "HEY answered HTTP 302 to /topics/4471829, not this write's success answer, so the write is not confirmed")
        XCTAssertEqual(log.ended.last, "World.PublishWorldPost:api_error", "the hooks hear the failure the caller gets")
    }

    func testAnEditSendsJsonAndLeavesOutWhatItWasNotGiven() async throws {
        let hey = mockHey(ok(worldPost), ok(worldPost))
        let log = OperationLog()
        let world = try hey.client(hooks: log).world
        try await world.updatePost(token: "a1b2c3d4", subject: "On writing even less")
        try await world.updatePost(token: "a1b2c3d4", subject: "", content: "")
        XCTAssertEqual(hey.requests.count, 2)
        let request = hey.requests[0]
        XCTAssertEqual(request.method, "PATCH")
        XCTAssertEqual(request.path, "/world/posts/a1b2c3d4.json")
        XCTAssertEqual(request.body, #"{"world_post":{"subject":"On writing even less"}}"#, "a nil content is left off the wire")
        let cleared = try JSONSerialization.jsonObject(with: Data(hey.requests[1].body.utf8)) as? [String: [String: String]]
        XCTAssertEqual(cleared, ["world_post": ["subject": "", "content": ""]], "an empty subject and content are sent, which clears them")
        XCTAssertEqual(log.started, ["World.UpdateWorldPost:world_post:true:nil", "World.UpdateWorldPost:world_post:true:nil"])
    }

    func testDeletingAndPinningAPostNameItByItsToken() async throws {
        let hey = mockHey(status(204), status(204), status(204))
        let world = try hey.client().world
        try await world.pinPost(postToken: "a1b2c3d4")
        try await world.unpinPost(postToken: "a1b2c3d4")
        try await world.deletePost(token: "a1b2c3d4")
        XCTAssertEqual(hey.requests.map { "\($0.method) \($0.path)" },
                       ["POST /world/posts/a1b2c3d4/pins.json", "DELETE /world/posts/a1b2c3d4/pins.json", "DELETE /world/posts/a1b2c3d4.json"])
    }

    func testAPostIsReadWithItsContent() async throws {
        let hey = mockHey(ok(worldPost))
        let post = try await hey.client().world.getPost(postToken: "a1b2c3d4").post
        XCTAssertEqual(post.token, "a1b2c3d4")
        XCTAssertEqual(hey.requests[0].path, "/world/posts/a1b2c3d4.json")
    }

    func testSubscribersExportAsTheCsvHeyStreamed() async throws {
        let hey = mockHey(Answer(status: 200, body: csv, headers: [("Content-Type", "text/csv")]))
        let log = OperationLog()
        let exported = try await hey.client(hooks: log).world.exportSubscribers(listEmailAddress: "david@example.com")
        XCTAssertEqual(String(decoding: exported, as: UTF8.self), csv)
        XCTAssertEqual(hey.requests.count, 1)
        let request = hey.requests[0]
        XCTAssertEqual(request.method, "GET")
        XCTAssertEqual(request.path, "/world/lists/david%40example.com/export.csv", "the list is named by an address, escaped as a path parameter is")
        XCTAssertEqual(request.header("Accept"), "text/csv")
        XCTAssertEqual(log.started, ["World.ExportWorldSubscribers:world_list:false:nil"])
    }

    func testAnImportUploadsTheCsvAsThePartHeyReads() async throws {
        let hey = mockHey(status(302, nil, [("Location", "/world/lists/david@example.com/imports/1")]))
        let log = OperationLog()
        try await hey.client(hooks: log).world.importSubscribers(listEmailAddress: "david@example.com", filename: "subscribers.csv", csv: Data(csv.utf8))
        XCTAssertEqual(hey.requests.count, 1)
        let request = hey.requests[0]
        XCTAssertEqual(request.method, "POST")
        XCTAssertEqual(request.path, "/world/lists/david%40example.com/imports")
        let contentType = request.header("Content-Type") ?? ""
        let prefix = "multipart/form-data; boundary="
        XCTAssertTrue(contentType.hasPrefix(prefix), contentType)
        let boundary = String(contentType.dropFirst(prefix.count))
        XCTAssertEqual(
            request.body,
            "--\(boundary)\r\nContent-Disposition: form-data; name=\"world_list_import[source]\"; filename=\"subscribers.csv\"\r\nContent-Type: application/octet-stream\r\n\r\n\(csv)\r\n--\(boundary)--\r\n")
        XCTAssertEqual(log.started, ["World.ImportWorldSubscribers:world_list:true:nil"])
    }

    /// HEY sends a file it refuses back to the upload form, and an account it holds back to a page of
    /// its own: neither is an import, and each is an error with its status and request id.
    func testAnImportRedirectedAnywhereButTheImportIsAnError() async throws {
        for location in [
            "/world/lists/david@example.com/imports/new",
            "/accounts/5/family_reactivations/new",
            "/world/lists/david@example.com/imports",
        ] {
            let hey = mockHey(status(303, nil, [("Location", location), ("X-Request-Id", "req-import")]))
            do {
                try await hey.client().world.importSubscribers(listEmailAddress: "david@example.com", filename: "", csv: Data("email_address\n".utf8))
                XCTFail("\(location): expected an error")
            } catch let error as HeyError {
                XCTAssertEqual(error.code, HeyError.codeAPI, location)
                XCTAssertEqual(error.httpStatus, 303, location)
                XCTAssertEqual(error.requestId, "req-import", location)
            }
            XCTAssertEqual(hey.requests.count, 1, location)
        }
    }

    func testOnlyTheImportsOwnPathIsAnImport() {
        let imports = FormSuccess.redirectsTo("/world/lists/*/imports/#")
        XCTAssertTrue(imports.matches(status: 302, location: "/world/lists/david@example.com/imports/1"))
        XCTAssertTrue(imports.matches(status: 303, location: "https://app.hey.com/world/lists/david%40example.com/imports/42?x=1"))
        XCTAssertFalse(imports.matches(status: 302, location: "/world/lists/david@example.com/imports/new"))
        XCTAssertFalse(imports.matches(status: 302, location: "/world/lists/david@example.com/imports/0"))
        XCTAssertFalse(imports.matches(status: 302, location: "/world/lists//imports/1"))
    }

    func testAnImportWithoutACsvNameGetsOne() throws {
        XCTAssertEqual(importFilename(""), "subscribers.csv")
        XCTAssertEqual(importFilename("people"), "people.csv")
        XCTAssertEqual(importFilename("people.csv"), "people.csv")
        XCTAssertEqual(importFilename("PEOPLE.CSV"), "PEOPLE.CSV.csv", "the suffix check is case-sensitive, as Go's is")
        let (_, body) = try subscriberImportBody(filename: "say \"hi\"\\now", csv: Data())
        XCTAssertTrue(
            String(decoding: body, as: UTF8.self).contains("filename=\"say \\\"hi\\\"\\\\now.csv\""),
            "a quote or backslash in the name is escaped rather than ending the field")
    }

    func testThePostTokenIsTheLastSegmentOfTheRedirectToThePost() async throws {
        let hey = mockHey(ok(identityJSON), status(303, nil, [("Location", "https://app.hey.com/world/posts/a1b2c3d4/?welcome=1")]))
        let token = try await hey.client().world.publish(subject: "On writing less", content: "<div>Fewer words.</div>")
        XCTAssertEqual(token, "a1b2c3d4", "the origin, a trailing slash and the query are not the token")
        for location in ["/world/posts/a1b2c3d4/edit", "/world/posts/", "/world/posts"] {
            let elsewhere = mockHey(ok(identityJSON), status(303, nil, [("Location", location)]))
            let refused = await assertThrows(
                HeyError.codeAPI, try await elsewhere.client().world.publish(subject: "On writing less", content: "<div>Fewer words.</div>"))
            XCTAssertEqual(refused?.httpStatus, 303, location)
        }
    }

    func testAnImportFilenameWithALineBreakIsRefusedBeforeAnythingIsSent() async throws {
        let hey = mockHey()
        for filename in ["a\r\nContent-Type: text/html\r\n", "a\nb.csv", "a\rb"] {
            await assertThrows(
                HeyError.codeUsage,
                try await hey.client().world.importSubscribers(listEmailAddress: "list@example.com", filename: filename, csv: Data("x".utf8)))
        }
        XCTAssertEqual(hey.requests.count, 0)
    }
}

/// A form body's pairs as `name=value` lines, in order, so they compare.
private func fields(_ body: String) -> [String] {
    formPairs(body).map { "\($0.0)=\($0.1)" }
}

private let worldPost = #"{"post":{"id":42,"token":"a1b2c3d4","subject":"On writing even less","summary":"Less","content":"<p>Less</p>","list_email_address":"david@example.com","delivered":false,"deliverable":true,"pinned_at":null,"url":"https://world.hey.com/david/less-a1b2c3d4","created_at":"2026-12-01T10:00:00Z","updated_at":"2026-12-11T10:00:00Z"}}"#
