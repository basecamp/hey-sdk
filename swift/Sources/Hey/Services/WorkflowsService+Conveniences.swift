import Foundation

/// One thread on a workflow stage.
public struct WorkflowStageTopic: Codable, Sendable, Equatable {
    /// The staging record that puts the thread on this stage.
    public var stagingId: Int
    /// The thread.
    public var topicId: Int
    /// The thread's subject; empty when HEY names none.
    public var subject: String
    /// How many emails the thread holds (HEY counts its notes separately); zero when HEY does
    /// not say.
    public var entryCount: Int

    public init(stagingId: Int, topicId: Int, subject: String, entryCount: Int) {
        self.stagingId = stagingId
        self.topicId = topicId
        self.subject = subject
        self.entryCount = entryCount
    }

    enum CodingKeys: String, CodingKey {
        case stagingId = "staging_id"
        case topicId = "topic_id"
        case subject
        case entryCount = "entry_count"
    }
}

/// A workflow stage and the threads on it.
public struct WorkflowStageView: Codable, Sendable, Equatable {
    /// The stage.
    public var id: Int
    /// The stage's name; empty when HEY names none.
    public var name: String
    /// The threads on the stage, in the order the stage shows them.
    public var topics: [WorkflowStageTopic]

    public init(id: Int, name: String, topics: [WorkflowStageTopic]) {
        self.id = id
        self.name = name
        self.topics = topics
    }

    /// The stage as the generated ``WorkflowsService/getStage(workflowId:stageId:)`` answers
    /// it, reduced to the threads' ids, subjects and email counts. A negative count, which HEY
    /// does not send, reads as zero.
    public init(_ stage: WorkflowStageDetail) {
        self.init(
            id: stage.id,
            name: stage.name ?? "",
            topics: (stage.topics ?? []).map { topic in
                WorkflowStageTopic(
                    stagingId: topic.stagingId, topicId: topic.id, subject: topic.name ?? "",
                    entryCount: max(0, Int(topic.emailsCount ?? 0)))
            })
    }
}

/// The stage view and plain-argument writes on top of the generated surface. Every call is one of
/// the generated operations.
extension WorkflowsService {
    /// The workflows on an account, alphabetically. A nil or zero id lists every account's.
    public func list(accountId: Int?) async throws -> [Workflow] {
        try await list().filter { accountId == nil || accountId == 0 || $0.accountId == accountId }
    }

    /// A workflow's stages, in position order.
    public func stages(workflowId: Int) async throws -> [WorkflowStage] {
        try await get(workflowId: workflowId).stages ?? []
    }

    /// One stage and the threads on it: what the generated `getStage` answers, as a
    /// ``WorkflowStageView``.
    public func stage(workflowId: Int, stageId: Int) async throws -> WorkflowStageView {
        WorkflowStageView(try await getStage(workflowId: workflowId, stageId: stageId))
    }

    /// Adds a workflow with one Untitled stage. No account — nil or a zero id — leaves HEY to pick
    /// your first.
    @discardableResult
    public func create(name: String, accountId: Int? = nil) async throws -> Workflow {
        let account = accountId.flatMap { $0 == 0 ? nil : $0 }
        return try await create(body: CreateWorkflowRequestContent(workflow: WorkflowParams(name: name), accountId: account))
    }

    /// Renames a workflow.
    public func update(workflowId: Int, name: String) async throws {
        try await update(workflowId: workflowId, body: UpdateWorkflowRequestContent(workflow: WorkflowParams(name: name)))
    }

    /// Adds a stage at the end of a workflow. Without a name, HEY names it Untitled.
    @discardableResult
    public func createStage(workflowId: Int, name: String? = nil) async throws -> WorkflowStageDetail {
        let named = name.flatMap { $0.isEmpty ? nil : OptionalWorkflowStageParams(name: $0) }
        return try await createStage(workflowId: workflowId, body: CreateWorkflowStageRequestContent(workflowStage: named))
    }

    /// Renames a workflow stage.
    public func updateStage(workflowId: Int, stageId: Int, name: String) async throws {
        try await updateStage(workflowId: workflowId, stageId: stageId, body: UpdateWorkflowStageRequestContent(workflowStage: WorkflowStageParams(name: name)))
    }

    /// Moves a stage to a position among the workflow's stages, counting from 0.
    public func moveStage(workflowId: Int, stageId: Int, position: Int) async throws {
        try await moveStage(workflowId: workflowId, body: MoveWorkflowStageRequestContent(id: stageId, position: try workflowPosition(position, of: "stage")))
    }

    /// Adds a topic to a workflow, in the stage named or, without one, the first stage.
    public func stageTopic(topicId: Int, workflowId: Int, stageId: Int? = nil) async throws {
        let stage = stageId.map { OptionalWorkflowStagingPayload(workflowStageId: $0) }
        try await createStaging(topicId: topicId, workflowId: workflowId, body: CreateWorkflowStagingRequestContent(workflowStaging: stage))
    }

    /// Moves a staged topic to another stage of its workflow.
    public func moveTopicToStage(topicId: Int, workflowId: Int, stageId: Int) async throws {
        try await moveStaging(topicId: topicId, workflowId: workflowId, body: MoveWorkflowStagingRequestContent(workflowStaging: WorkflowStagingPayload(workflowStageId: stageId)))
    }

    /// Moves a staged topic to a position on a stage, counting from 0. The stage may be another of
    /// the workflow's stages; `stagingId` is the thread's ``WorkflowStageTopic/stagingId``.
    public func repositionTopic(workflowId: Int, stageId: Int, stagingId: Int, position: Int) async throws {
        try await repositionStaging(workflowId: workflowId, stageId: stageId, body: RepositionWorkflowStagingRequestContent(id: stagingId, position: try workflowPosition(position, of: "thread")))
    }

    /// Takes a topic off a workflow.
    public func unstageTopic(topicId: Int, workflowId: Int) async throws {
        try await deleteStaging(topicId: topicId, workflowId: workflowId)
    }
}

/// A position HEY can be sent: from 0 up to the largest 32-bit integer.
private func workflowPosition(_ position: Int, of kind: String) throws -> Int32 {
    guard position >= 0, let exact = Int32(exactly: position) else {
        throw HeyError.usage(message: "\(kind) position \(position) is out of range")
    }
    return exact
}
