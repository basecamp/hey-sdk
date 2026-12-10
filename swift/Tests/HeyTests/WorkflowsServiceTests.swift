import Foundation
import XCTest

@testable import Hey

final class WorkflowsServiceTests: XCTestCase {
    private let stagings = "/topics/4471829/workflows/8801/stagings"

    func testTheListIsEveryAccountsWorkflowsOrOneAccounts() async throws {
        let workflows = #"[{"id":8801,"account_id":77,"name":"Hiring"},{"id":8802,"account_id":78,"name":"Sales pipeline"}]"#
        let hey = mockHey(ok(workflows), ok(workflows))
        let client = try hey.client()
        let onOne = try await client.workflows.list(accountId: 77)
        let onEvery = try await client.workflows.list(accountId: nil)
        XCTAssertEqual(onOne.map(\.id), [8801])
        XCTAssertEqual(onEvery.map(\.id), [8801, 8802])
        XCTAssertEqual(hey.requests[0].method, "GET")
        XCTAssertEqual(hey.requests[0].path, "/workflows.json")
    }

    func testTheStagesComeOffTheWorkflowItself() async throws {
        let hey = mockHey(ok(#"{"id":8801,"name":"Hiring","stages":[{"id":5512,"name":"Applied"},{"id":5513}]}"#), ok(#"{"id":8801}"#))
        let client = try hey.client()
        let stages = try await client.workflows.stages(workflowId: 8801)
        XCTAssertEqual(stages.map(\.id), [5512, 5513])
        XCTAssertEqual(hey.requests[0].path, "/workflows/8801.json")
        let none = try await client.workflows.stages(workflowId: 8801)
        XCTAssertEqual(none, [], "a workflow without stages has none rather than a missing list")
    }

    func testAWorkflowIsMadeOnTheAccountItNamesOrOnTheOneHeyPicks() async throws {
        let made = status(201, #"{"id":8801,"account_id":77,"name":"Hiring","stages":[{"id":5512,"name":"Untitled"}]}"#)
        let hey = mockHey(made, made)
        let client = try hey.client()
        let workflow = try await client.workflows.create(name: "Hiring", accountId: 77)
        try await client.workflows.create(name: "Hiring", accountId: 0)
        XCTAssertEqual(workflow.id, 8801)
        XCTAssertEqual(workflow.stages?.map(\.name), ["Untitled"])
        XCTAssertEqual(hey.requests[0].method, "POST")
        XCTAssertEqual(hey.requests[0].path, "/workflows.json")
        assertJSON(hey.requests[0].body, #"{"workflow":{"name":"Hiring"},"account_id":77}"#)
        assertJSON(hey.requests[1].body, #"{"workflow":{"name":"Hiring"}}"#, "a zero account id is no account")
    }

    func testAStageIsMadeNamedOrUntitled() async throws {
        let made = status(201, #"{"id":5514,"name":"Shortlist","workflow_id":8801}"#)
        let hey = mockHey(made, made)
        let client = try hey.client()
        let stage = try await client.workflows.createStage(workflowId: 8801, name: "Shortlist")
        XCTAssertEqual(stage.id, 5514)
        try await client.workflows.createStage(workflowId: 8801)
        XCTAssertEqual(hey.requests[0].path, "/workflows/8801/stages.json")
        assertJSON(hey.requests[0].body, #"{"workflow_stage":{"name":"Shortlist"}}"#)
        assertJSON(hey.requests[1].body, "{}")
    }

    func testTheWritesWithNoContentSendTheirJSON() async throws {
        let hey = mockHey(status(204), status(204), status(204), status(204), status(204), status(204), status(204), status(204), status(204), status(204))
        let client = try hey.client()
        try await client.workflows.update(workflowId: 8801, name: "Jobs")
        try await client.workflows.delete(workflowId: 8801)
        try await client.workflows.updateStage(workflowId: 8801, stageId: 5512, name: "Applied")
        try await client.workflows.deleteStage(workflowId: 8801, stageId: 5512)
        try await client.workflows.moveStage(workflowId: 8801, stageId: 5512, position: 2)
        try await client.workflows.clearStage(workflowId: 8801, stageId: 5512)
        try await client.workflows.stageTopic(topicId: 4471829, workflowId: 8801, stageId: 5513)
        try await client.workflows.moveTopicToStage(topicId: 4471829, workflowId: 8801, stageId: 5513)
        try await client.workflows.repositionTopic(workflowId: 8801, stageId: 5513, stagingId: 9901, position: 0)
        try await client.workflows.unstageTopic(topicId: 4471829, workflowId: 8801)
        XCTAssertEqual(hey.requests.map { "\($0.method) \($0.path)" }, [
            "PATCH /workflows/8801.json",
            "DELETE /workflows/8801.json",
            "PATCH /workflows/8801/stages/5512.json",
            "DELETE /workflows/8801/stages/5512.json",
            "POST /workflows/8801/stage_moves.json",
            "DELETE /workflows/8801/stages/5512/stagings/destroy_all.json",
            "POST \(stagings).json",
            "PATCH \(stagings).json",
            "POST /workflows/8801/stages/5513/staging_moves.json",
            "DELETE \(stagings).json",
        ])
        assertJSON(hey.requests[0].body, #"{"workflow":{"name":"Jobs"}}"#)
        assertJSON(hey.requests[4].body, #"{"id":5512,"position":2}"#)
        assertJSON(hey.requests[6].body, #"{"workflow_staging":{"workflow_stage_id":5513}}"#)
        assertJSON(hey.requests[8].body, #"{"id":9901,"position":0}"#)
    }

    func testATopicIsStagedInTheFirstStageWhenNoneIsNamed() async throws {
        let hey = mockHey(status(204))
        try await hey.client().workflows.stageTopic(topicId: 4471829, workflowId: 8801)
        assertJSON(hey.requests[0].body, "{}")
    }

    func testAPositionHEYCannotBeSentIsRefusedBeforeSending() async throws {
        let hey = mockHey(status(204))
        let client = try hey.client()
        for position in [-1, Int.max] {
            await assertThrows(HeyError.codeUsage, try await client.workflows.moveStage(workflowId: 8801, stageId: 5512, position: position))
            await assertThrows(HeyError.codeUsage, try await client.workflows.repositionTopic(workflowId: 8801, stageId: 5513, stagingId: 9901, position: position))
        }
        XCTAssertEqual(hey.requests.count, 0)
    }

    func testARedirectAnsweringAWriteIsAnErrorAndIsNotFollowed() async throws {
        let hey = mockHey(status(303, nil, [("Location", "/account/billing")]))
        await assertThrows(HeyError.codeAPI, try await hey.client().workflows.delete(workflowId: 8801))
        XCTAssertEqual(hey.requests.count, 1)
    }

    func testAStageAndItsThreadsAreReadAsJSON() async throws {
        let hey = mockHey(ok(
            #"{"id":5512,"name":"Applied","workflow_id":8801,"topics":["#
                + #"{"id":4471829,"name":"Application","status":"active","staging_id":91,"emails_count":3,"notes_count":1},"#
                + #"{"id":4471830,"staging_id":92}]}"#))
        let log = OperationLog()
        let stage = try await hey.client(hooks: log).workflows.stage(workflowId: 8801, stageId: 5512)
        XCTAssertEqual(stage.id, 5512)
        XCTAssertEqual(stage.name, "Applied")
        XCTAssertEqual(stage.topics, [
            WorkflowStageTopic(stagingId: 91, topicId: 4471829, subject: "Application", entryCount: 3),
            WorkflowStageTopic(stagingId: 92, topicId: 4471830, subject: "", entryCount: 0),
        ], "the email count alone, and a sparse thread as defaults, in the order HEY lists them")
        let request = try XCTUnwrap(hey.requests.first)
        XCTAssertEqual(request.path, "/workflows/8801/stages/5512.json")
        XCTAssertEqual(request.header("Accept"), "application/json")
        XCTAssertEqual(log.started, ["Workflows.GetWorkflowStage:workflow_stage:false:5512"])
    }

    func testAStageAnswerThatWillNotReadEndsTheOperationWithThatError() async throws {
        let hey = mockHey(ok(#"{"name":"a stage with no id"}"#))
        let transcript = Transcript()
        let client = try hey.client(hooks: transcript)
        await assertThrows(HeyError.codeAPI, try await client.workflows.stage(workflowId: 8801, stageId: 5))
        XCTAssertEqual(transcript.log, [
            "start:Workflows.GetWorkflowStage:workflow_stage:false:5",
            "request:GET:1",
            "response:200:nil",
            "end:GetWorkflowStage:api_error",
        ])
    }

    func testAStageHEYDoesNotHaveIsNotFound() async throws {
        let hey = mockHey(status(404, #"{"error":"Not Found"}"#))
        await assertThrows(HeyError.codeNotFound, try await hey.client().workflows.stage(workflowId: 8801, stageId: 5512))
    }
}

private func assertJSON(_ actual: String, _ expected: String, _ message: String = "", file: StaticString = #filePath, line: UInt = #line) {
    let decode = { (text: String) in try? JSONSerialization.jsonObject(with: Data(text.utf8)) as? NSDictionary }
    XCTAssertEqual(decode(actual), decode(expected), message, file: file, line: line)
}
