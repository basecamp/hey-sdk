import Foundation
import XCTest

@testable import Hey

/// One hand-written form convenience and the answers HEY gives it.
private struct FormWrite: Sendable {
    let name: String
    let call: @Sendable (HeyClient) async throws -> Void
    /// The status HEY answers the write with when it goes through, and the Location it names; no
    /// Location is a 2xx document.
    let successStatus: Int
    let success: String?
    /// Redirects that look like success but are not: another record's page, or the page an action
    /// sends a refusal to.
    var elsewhere: [String] = []
    /// A write that makes a second request once the first succeeds, whose success has a test of its
    /// own.
    var refusalsOnly = false
}

private let createParams = CreateCalendarEventParams(calendarId: 1, title: "Standup", startsAt: "2026-04-06", allDay: true)

private let formWrites: [FormWrite] = [
    FormWrite(name: "Snippets.create", call: { try await $0.snippets.create(name: "Sig", content: "Thanks") }, successStatus: 303, success: "/snippets"),
    FormWrite(
        name: "Snippets.update", call: { try await $0.snippets.update(snippetId: 7, name: "Sig", content: "") }, successStatus: 303,
        success: "/snippets", elsewhere: ["/snippets/7"]),
    FormWrite(name: "Snippets.delete", call: { try await $0.snippets.delete(snippetId: 7) }, successStatus: 303, success: "/snippets"),
    FormWrite(
        name: "Collections.create", call: { try await $0.collections.create(params: CreateCollectionParams(name: "Kitchen")) },
        successStatus: 303, success: "/collections", elsewhere: ["/collections/12"]),
    FormWrite(
        name: "Collections.delete", call: { try await $0.collections.delete(collectionId: 12) }, successStatus: 303,
        success: "/collections", elsewhere: ["/collections/12"]),
    FormWrite(
        name: "Collections.addTopic", call: { try await $0.collections.addTopic(topicId: 41, collectionId: 12) }, successStatus: 303,
        success: "/topics/41", elsewhere: ["/topics/42", "/topics/41/collecting/new"]),
    FormWrite(
        name: "Collections.removeTopic", call: { try await $0.collections.removeTopic(topicId: 41, collectionId: 12) }, successStatus: 303,
        success: "/topics/41", elsewhere: ["/topics/42"]),
    FormWrite(
        name: "Clips.create", call: { try await $0.clips.create(entryId: 5512, content: "Tuesday") }, successStatus: 200, success: nil,
        elsewhere: ["/clips"]),
    FormWrite(name: "Clips.delete", call: { try await $0.clips.delete(clipId: 9182) }, successStatus: 200, success: nil, elsewhere: ["/clips"]),
    FormWrite(
        name: "BulkReplies.undo", call: { try await $0.bulkReplies.undo(bulkReplyId: 77) }, successStatus: 303,
        success: "/bulk_replies/77?notice=Undone&native_undo=true", elsewhere: ["/", "/bulk_replies/78"]),
    FormWrite(
        name: "Publications.unpublish", call: { try await $0.publications.unpublish(topicId: 41) }, successStatus: 303, success: "/topics/41",
        elsewhere: ["/topics/42"]),
    FormWrite(name: "Workflows.create", call: { try await $0.workflows.create(name: "Hiring") }, successStatus: 303, success: "/workflows"),
    FormWrite(
        name: "Workflows.update", call: { try await $0.workflows.update(workflowId: 8801, name: "Hiring") }, successStatus: 303,
        success: "/workflows/8801", elsewhere: ["/workflows/8802", "/workflows"]),
    FormWrite(name: "Workflows.delete", call: { try await $0.workflows.delete(workflowId: 8801) }, successStatus: 303, success: "/workflows"),
    FormWrite(
        name: "Workflows.createStage", call: { try await $0.workflows.createStage(workflowId: 8801) }, successStatus: 204, success: nil,
        elsewhere: ["/workflows/8801"]),
    FormWrite(
        name: "Workflows.updateStage", call: { try await $0.workflows.updateStage(workflowId: 8801, stageId: 5512, name: "Applied") },
        successStatus: 303, success: "/workflows/8801/stages/5512", elsewhere: ["/workflows/8801/stages/5513", "/workflows/8802/stages/5512"]),
    FormWrite(
        name: "Workflows.deleteStage", call: { try await $0.workflows.deleteStage(workflowId: 8801, stageId: 5512) }, successStatus: 204,
        success: nil, elsewhere: ["/workflows/8801"]),
    FormWrite(
        name: "Workflows.moveTopicToStage", call: { try await $0.workflows.moveTopicToStage(topicId: 41, workflowId: 8801, stageId: 5512) },
        successStatus: 303, success: "/topics/41/workflows", elsewhere: ["/topics/42/workflows"]),
    FormWrite(
        name: "Workflows.unstageTopic", call: { try await $0.workflows.unstageTopic(topicId: 41, workflowId: 8801) }, successStatus: 303,
        success: "/topics/41/workflows", elsewhere: ["/topics/42/workflows", "/topics/42"]),
    FormWrite(
        name: "Workflows.unstageTopic on a mobile app", call: { try await $0.workflows.unstageTopic(topicId: 41, workflowId: 8801) },
        successStatus: 303, success: "/topics/41"),
    FormWrite(
        name: "TimeTracks.createCategory", call: { try await $0.timeTracks.createCategory(title: "Deep work") }, successStatus: 303,
        success: "/calendar/time_tracks/categories"),
    FormWrite(
        name: "TimeTracks.updateCategory", call: { try await $0.timeTracks.updateCategory(categoryId: 31, title: "Deep work") },
        successStatus: 303, success: "/calendar/time_tracks/categories/31",
        elsewhere: ["/calendar/time_tracks/categories/32", "/calendar/time_tracks/categories"]),
    FormWrite(
        name: "TimeTracks.deleteCategory", call: { try await $0.timeTracks.deleteCategory(categoryId: 31) }, successStatus: 303,
        success: "/calendar/time_tracks/categories"),
    FormWrite(
        name: "World.updatePost", call: { try await $0.world.updatePost(token: "a1b2c3d4", subject: "Hello", content: "") }, successStatus: 303,
        success: "/world/posts/a1b2c3d4", elsewhere: ["/world/posts/ffffffff"]),
    FormWrite(
        name: "World.deletePost", call: { try await $0.world.deletePost(token: "a1b2c3d4") }, successStatus: 303, success: "/world/lists/david",
        elsewhere: ["/world/lists", "/world/posts/a1b2c3d4"]),
    FormWrite(
        name: "World.deletePost from a native app", call: { try await $0.world.deletePost(token: "a1b2c3d4") }, successStatus: 303,
        success: "/recede_historical_location", elsewhere: ["/recede_historical_location/x", "/resume_historical_location"]),
    FormWrite(
        name: "World.importSubscribers",
        call: { try await $0.world.importSubscribers(listEmailAddress: "david@example.com", filename: "subscribers.csv", csv: Data("email_address\n".utf8)) },
        successStatus: 303, success: "/world/lists/david@example.com/imports/12", elsewhere: ["/world/lists/david@example.com/imports/new"]),
    FormWrite(
        name: "World.publish", call: { _ = try await $0.world.publish(subject: "Hello", content: "World") }, successStatus: 303,
        success: "/world/posts/a1b2c3d4", elsewhere: ["/messages/5/edit", "/topics/5?expanded_draft=6", "/world/posts/new", "/world/posts/A1B2C3D4"]),
    FormWrite(
        name: "CalendarEvents.create", call: { _ = try await $0.calendarEvents.create(params: createParams) }, successStatus: 201, success: nil,
        elsewhere: ["/calendar/events/99"]),
    FormWrite(
        name: "CalendarEvents.updateEvent", call: { _ = try await $0.calendarEvents.updateEvent(eventId: 99, params: UpdateCalendarEventParams()) },
        successStatus: 200, success: nil, elsewhere: ["/calendar/events/99"]),
    FormWrite(
        name: "CalendarEvents.update", call: { try await $0.calendarEvents.update(eventId: 99, update: CalendarEventUpdate(title: "Standup")) },
        successStatus: 200, success: nil, elsewhere: ["/calendar/events/99"]),
    FormWrite(
        name: "CalendarEvents.updateOccurrence",
        call: {
            _ = try await $0.calendarEvents.updateOccurrence(
                occurrence: try OccurrenceId(eventId: 99, date: "2026-04-06"), scope: .thisOnly, params: UpdateCalendarEventParams())
        },
        successStatus: 200, success: nil, elsewhere: ["/calendar/events/99", "/calendar/cover"]),
    FormWrite(
        name: "Extenzions.create", call: { _ = try await $0.extenzions.create(accountId: 1, params: CreateExtenzionParams(name: "sales")) },
        successStatus: 201, success: nil, elsewhere: ["/accounts/1/domains/extenzions"]),
    FormWrite(
        name: "Extenzions.update",
        call: { _ = try await $0.extenzions.update(accountId: 1, extenzionId: 99, params: UpdateExtenzionParams(name: "sales")) },
        successStatus: 200, success: nil, elsewhere: ["/accounts/1/domains/extenzions/99"]),
    FormWrite(
        name: "Publications.publish", call: { _ = try await $0.publications.publish(topicId: 41) }, successStatus: 303,
        success: "/topics/41/publication/edit", elsewhere: ["/topics/41", "/topics/42/publication/edit"], refusalsOnly: true),
    FormWrite(
        name: "Workflows.stageTopic", call: { try await $0.workflows.stageTopic(topicId: 41, workflowId: 8801, stageId: 5512) },
        successStatus: 303, success: "/topics/41/workflows", elsewhere: ["/topics/42/workflows"], refusalsOnly: true),
]

/// The pages HEY's account guards send a write to before it runs.
private let guardPages = [
    "/accounts/1/reactivation/new",
    "/accounts/1/closed",
    "/accounts/1/family_reactivations/new",
    "/accounts/1/suspension",
    "/accounts",
]

/// What a write answered with a document carries: enough for a recording and an extenzion to read.
private let documentJSON = #"{"id":99,"type":"Calendar::Event","name":"sales","app_url":"https://app.hey.com/contacts/4821"}"#

/// HEY's answer to the write: the status, the Location when there is one, and a request id. A 2xx
/// other than a 204 carries a document.
private func formAnswer(_ code: Int, _ location: String?) -> Answer {
    var headers = [("X-Request-Id", "req-guarded")]
    if let location { headers.append(("Location", location)) }
    if (200...299).contains(code), code != 204 { return Answer(status: code, body: documentJSON, headers: headers) }
    return Answer(status: code, headers: headers)
}

/// A mock that answers the sender read a publish makes with the identity, and every other request
/// with answer.
private func formMock(_ answer: Answer) -> MockHey {
    MockHey { _, request in request.path == "/identity.json" ? ok(identityJSON) : answer }
}

/// The form writes the mock saw: every request but the identity read.
private func writes(_ hey: MockHey) -> [RecordedRequest] {
    hey.requests.filter { $0.path != "/identity.json" }
}

final class FormSuccessTests: XCTestCase {
    func testEachFormWriteSucceedsOnItsOwnAnswerWithoutFollowingIt() async throws {
        for write in formWrites where !write.refusalsOnly {
            let hey = formMock(formAnswer(write.successStatus, write.success))
            do {
                try await write.call(try hey.client())
            } catch {
                XCTFail("\(write.name): expected success, got \(error)")
            }
            XCTAssertEqual(writes(hey).count, 1, "\(write.name): one request, and no redirect followed")
        }
    }

    func testAnAccountGuardRedirectIsAnAPIErrorWithItsStatusAndRequestId() async throws {
        for write in formWrites {
            for code in [302, 303] {
                for page in guardPages {
                    let hey = formMock(formAnswer(code, page))
                    let refused = await assertThrows(HeyError.codeAPI, try await write.call(try hey.client()))
                    XCTAssertEqual(refused?.httpStatus, code, "\(write.name) \(page)")
                    XCTAssertEqual(refused?.requestId, "req-guarded", "\(write.name) \(page)")
                    XCTAssertEqual(refused?.isRetryable, false, "\(write.name) \(page)")
                    XCTAssertEqual(writes(hey).count, 1, "\(write.name) \(page): one request, and no redirect followed")
                }
            }
        }
    }

    func testARedirectElsewhereIsAnAPIError() async throws {
        for write in formWrites {
            for location in write.elsewhere {
                let hey = formMock(formAnswer(303, location))
                let refused = await assertThrows(HeyError.codeAPI, try await write.call(try hey.client()))
                XCTAssertEqual(refused?.httpStatus, 303, "\(write.name) \(location)")
                XCTAssertEqual(writes(hey).count, 1, "\(write.name) \(location)")
            }
        }
    }

    /// A write that redirects on success does not take a 2xx for one, nor any 3xx but a 302 or 303;
    /// a write answered with a document takes no 3xx at all.
    func testAnyOtherStatusIsAnAPIError() async throws {
        for write in formWrites {
            var codes = [301, 307, 308]
            if write.success != nil { codes += [200, 204] }
            for code in codes {
                let hey = formMock(formAnswer(code, write.success ?? "/clips"))
                let refused = await assertThrowsHeyError(try await write.call(try hey.client()))
                XCTAssertEqual(refused?.httpStatus, code, "\(write.name) HTTP \(code)")
                XCTAssertEqual(writes(hey).count, 1, "\(write.name) HTTP \(code)")
            }
        }
    }

    func testTheHooksHearTheOperationEndWithTheRefusal() async throws {
        for write in formWrites {
            let hey = formMock(formAnswer(303, "/accounts/1/reactivation/new"))
            let log = OperationLog()
            await assertThrows(HeyError.codeAPI, try await write.call(try hey.client(hooks: log)))
            // A publish reads the default sender first, an operation of its own.
            XCTAssertEqual(log.started.count, log.ended.count, write.name)
            XCTAssertTrue(log.ended.last?.hasSuffix(":api_error") == true, "\(write.name): \(log.ended)")
        }
    }

    func testTheRequestHookHearsTheRefusalToo() async throws {
        let hey = formMock(formAnswer(303, "/accounts/1/closed"))
        let transcript = Transcript()
        await assertThrows(HeyError.codeAPI, try await hey.client(hooks: transcript).snippets.create(name: "Sig", content: "Thanks"))
        XCTAssertEqual(transcript.log, [
            "start:Snippets.CreateSnippet:snippet:true:nil",
            "request:POST:1",
            "response:303:api_error",
            "end:CreateSnippet:api_error",
        ])
    }

    func testTheMessageNamesWhereHEYSentTheWriteWithoutItsQuery() async throws {
        let hey = formMock(formAnswer(303, "https://app.hey.com/accounts/1/reactivation/new?token=secret"))
        let refused = await assertThrows(HeyError.codeAPI, try await hey.client().snippets.delete(snippetId: 7))
        XCTAssertEqual(
            refused?.message,
            "HEY answered HTTP 303 to https://app.hey.com/accounts/1/reactivation/new, not this write's success answer, so the write is not confirmed")
    }

    func testStagingATopicSucceedsOnBothRedirectsAndTheMobileAnswer() async throws {
        for first in ["/topics/41/workflows", "/topics/41"] {
            let hey = mockHey(formAnswer(303, first), formAnswer(302, "/topics/41/workflows"))
            try await hey.client().workflows.stageTopic(topicId: 41, workflowId: 8801, stageId: 5512)
            XCTAssertEqual(hey.requests.count, 2, first)
            XCTAssertEqual(hey.requests[0].header("Accept"), browserAcceptHeader)
        }
        let selected = mockHey(formAnswer(303, "/topics/41/workflows"), formAnswer(303, "/accounts/1/closed"))
        let refused = await assertThrows(HeyError.codeAPI, try await selected.client().workflows.stageTopic(topicId: 41, workflowId: 8801, stageId: 5512))
        XCTAssertEqual(refused?.httpStatus, 303)
        XCTAssertEqual(selected.requests.count, 2, "the topic was filed before the stage selection was turned away")
        let mobileMove = mockHey(formAnswer(303, "/topics/41"))
        // Moving takes only the topic's workflows.
        await assertThrows(
            HeyError.codeAPI, try await mobileMove.client().workflows.moveTopicToStage(topicId: 41, workflowId: 8801, stageId: 5512))
    }

    func testPublishingReadsThePublicationBackOnlyAfterItsOwnRedirect() async throws {
        let hey = mockHey(formAnswer(303, "/topics/41/publication/edit"), ok(#"{"published":true,"url":"https://hey.com/x"}"#))
        let log = OperationLog()
        let publication = try await hey.client(hooks: log).publications.publish(topicId: 41)
        XCTAssertEqual(publication.url, "https://hey.com/x")
        XCTAssertEqual(log.started.count, 1, "both requests are one operation")
        XCTAssertEqual(hey.requests.count, 2)
        XCTAssertEqual(hey.requests[1].method, "GET")
        let refused = mockHey(formAnswer(303, "/accounts/1/suspension"))
        await assertThrows(HeyError.codeAPI, try await refused.client().publications.publish(topicId: 41))
        XCTAssertEqual(refused.requests.count, 1, "nothing is read back after a refusal")
    }

    func testTheDocumentWritesAskForAnyRepresentation() async throws {
        let calls: [(String, @Sendable (HeyClient) async throws -> Void, Int)] = [
            ("Clips.create", { try await $0.clips.create(entryId: 1, content: "x") }, 200),
            ("Clips.delete", { try await $0.clips.delete(clipId: 1) }, 200),
            ("Workflows.createStage", { try await $0.workflows.createStage(workflowId: 8801) }, 204),
            ("Workflows.deleteStage", { try await $0.workflows.deleteStage(workflowId: 8801, stageId: 5512) }, 204),
        ]
        for (name, call, code) in calls {
            let hey = mockHey(formAnswer(code, nil))
            try await call(try hey.client())
            XCTAssertEqual(hey.requests.first?.header("Accept"), "*/*", "\(name): a browser Accept gets a 406 or a redirect")
        }
    }

    func testACalendarWriteWithNoRecordingIsAnAPIErrorAndAnExtenzionWithNoBodyIsNil() async throws {
        let hey = mockHey(Answer(status: 201, body: "", headers: [("X-Request-Id", "req-empty")]))
        let refused = await assertThrows(HeyError.codeAPI, try await hey.client().calendarEvents.create(params: createParams))
        XCTAssertEqual(refused?.httpStatus, 201)
        XCTAssertEqual(refused?.requestId, "req-empty")
        let extenzion = mockHey(Answer(status: 201, body: ""))
        let created = try await extenzion.client().extenzions.create(accountId: 1, params: CreateExtenzionParams(name: "sales"))
        XCTAssertNil(created)
    }

    func testTheRawFormTransportStillHandsBackAnyRedirect() async throws {
        let hey = mockHey(formAnswer(303, "/accounts/1/reactivation/new"))
        let client = try hey.client()
        let answer = try await client.sendForm(client.form(.post, "/workflows"))
        XCTAssertEqual(answer.status, 303)
        XCTAssertEqual(answer.location, "/accounts/1/reactivation/new")
    }

    func testTheMatcherComparesThePathOnly() {
        let want = FormSuccess.redirectsTo("/workflows/8801")
        for location in [
            "/workflows/8801", "/workflows/8801/", "/workflows/8801?notice=Saved", "https://app.hey.com/workflows/8801",
            "https://elsewhere.example/workflows/8801#top",
        ] {
            XCTAssertTrue(want.matches(status: 303, location: location), location)
            XCTAssertTrue(want.matches(status: 302, location: location), location)
        }
        for location in ["", "/workflows/88010", "/workflows/8801/edit", "/workflows", "workflows", "::"] {
            XCTAssertFalse(want.matches(status: 303, location: location), location)
        }
        XCTAssertFalse(want.matches(status: 303, location: nil))
        for code in [200, 204, 301, 307, 308] {
            XCTAssertFalse(want.matches(status: code, location: "/workflows/8801"), "HTTP \(code)")
        }
        let document = FormSuccess.answersDocument()
        XCTAssertTrue(document.matches(status: 200, location: nil))
        XCTAssertTrue(document.matches(status: 204, location: nil))
        XCTAssertFalse(document.matches(status: 303, location: "/clips"))
    }

    func testAWildcardStandsForOneSegmentAndANumberForAPositiveInteger() {
        let imports = FormSuccess.redirectsTo("/world/lists/*/imports/#")
        let cases: [(String, Bool)] = [
            ("/world/lists/david@example.com/imports/12", true),
            ("/world/lists/david%40example.com/imports/12", true),
            ("/world/lists//imports/12", false),
            ("/world/lists/david/imports/0", false),
            ("/world/lists/david/imports/-3", false),
            ("/world/lists/david/imports/+3", false),
            ("/world/lists/david/imports/new", false),
        ]
        for (location, matches) in cases {
            XCTAssertEqual(imports.matches(status: 302, location: location), matches, location)
        }
    }

    func testAHexSegmentIsOneOrMoreLowercaseHexadecimalDigits() {
        let posts = FormSuccess.redirectsTo("/world/posts/{hex}")
        let cases: [(String, Bool)] = [
            ("/world/posts/a1b2c3d4", true),
            ("/world/posts/0", true),
            ("/world/posts/deadbeef/", true),
            ("/world/posts/new", false),
            ("/world/posts/A1B2C3D4", false),
            ("/world/posts/a1b2c3dg", false),
            ("/world/posts/", false),
            ("/world/posts/a1b2/edit", false),
            ("/world/posts/%7Bhex%7D", false),
        ]
        for (location, matches) in cases {
            XCTAssertEqual(posts.matches(status: 303, location: location), matches, location)
        }
        XCTAssertTrue(FormSuccess.redirectsToExactly("world", "posts", "{hex}").matches(status: 303, location: "/world/posts/%7Bhex%7D"), "a caller's value is never the wildcard")
    }

    func testACallersValueIsMatchedLiterally() {
        for token in ["*", "#"] {
            let exact = FormSuccess.redirectsToExactly("world", "posts", token)
            XCTAssertFalse(exact.matches(status: 303, location: "/world/posts/a1b2c3d4"), token)
            XCTAssertTrue(exact.matches(status: 303, location: "/world/posts/\(percentEncodeComponent(token))"), token)
        }
    }

    /// The public form transport hands back any 302 or 303, so a convenience built on it would take
    /// an account guard's redirect for success. Every form a service file builds declares its success
    /// where it is built: client.form with success:, or submitsForm on a modelled route.
    func testEveryFormConvenienceDeclaresItsSuccess() throws {
        let services = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("Sources/Hey/Services")
        let files = try FileManager.default.contentsOfDirectory(at: services, includingPropertiesForKeys: nil)
            .filter { $0.pathExtension == "swift" }
        XCTAssertFalse(files.isEmpty, "no service files found under \(services.path)")
        var forms = 0
        for file in files {
            let source = try String(contentsOf: file, encoding: .utf8)
            for call in calls(of: "client.form(", in: source) {
                forms += 1
                XCTAssertTrue(call.contains("success:"), "\(file.lastPathComponent) builds a form without declaring its success: \(call)")
            }
            for call in calls(of: "client.request(", in: source) where !call.hasPrefix("client.request(.get") {
                XCTFail("\(file.lastPathComponent) sends a write through client.request, which follows redirects and declares no success; use client.form(_:_:success:): \(call)")
            }
            for raw in ["formRepresentation()", "sendForm("] where source.contains(raw) {
                XCTFail("\(file.lastPathComponent) sends a form through \(raw), which declares no success; use submitsForm or client.form(_:_:success:)")
            }
        }
        XCTAssertGreaterThan(forms, 20, "the scan found the form conveniences")
    }
}

/// Every call of callee in source, from its name to its closing parenthesis, however many lines it
/// takes.
private func calls(of callee: String, in source: String) -> [String] {
    var found: [String] = []
    var rest = source[...]
    while let start = rest.range(of: callee) {
        var depth = 1
        var end = start.upperBound
        while end < rest.endIndex, depth > 0 {
            if rest[end] == "(" { depth += 1 } else if rest[end] == ")" { depth -= 1 }
            end = rest.index(after: end)
        }
        found.append(String(rest[start.lowerBound..<end]))
        rest = rest[end...]
    }
    return found
}
