package com.basecamp.hey.services

import com.basecamp.hey.HeyClient
import com.basecamp.hey.generated.models.CreateWorkflowRequestContent
import com.basecamp.hey.generated.models.CreateWorkflowStageRequestContent
import com.basecamp.hey.generated.models.CreateWorkflowStagingRequestContent
import com.basecamp.hey.generated.models.MoveWorkflowStageRequestContent
import com.basecamp.hey.generated.models.MoveWorkflowStagingRequestContent
import com.basecamp.hey.generated.models.OptionalWorkflowStageParams
import com.basecamp.hey.generated.models.OptionalWorkflowStagingPayload
import com.basecamp.hey.generated.models.RepositionWorkflowStagingRequestContent
import com.basecamp.hey.generated.models.UpdateWorkflowRequestContent
import com.basecamp.hey.generated.models.UpdateWorkflowStageRequestContent
import com.basecamp.hey.generated.models.Workflow
import com.basecamp.hey.generated.models.WorkflowParams
import com.basecamp.hey.generated.models.WorkflowStage
import com.basecamp.hey.generated.models.WorkflowStageDetail
import com.basecamp.hey.generated.models.WorkflowStageParams
import com.basecamp.hey.generated.models.WorkflowStagingPayload
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import com.basecamp.hey.generated.services.WorkflowsService as GeneratedWorkflowsService

/** One thread on a workflow stage. */
@Serializable
data class WorkflowStageTopic(
    /** The staging record that puts the thread on this stage. */
    @SerialName("staging_id") val stagingId: Long,
    /** The thread. */
    @SerialName("topic_id") val topicId: Long,
    /** The thread's subject; empty when HEY names none. */
    val subject: String,
    /** How many emails the thread holds (HEY counts its notes separately); zero when HEY does not say. */
    @SerialName("entry_count") val entryCount: Long,
)

/** A workflow stage and the threads on it. */
@Serializable
data class WorkflowStageView(
    /** The stage. */
    val id: Long,
    /** The stage's name; empty when HEY names none. */
    val name: String,
    /** The threads on the stage, in the order the stage shows them. */
    val topics: List<WorkflowStageTopic>,
) {
    companion object {
        /**
         * The stage as the generated [GeneratedWorkflowsService.getStage] answers it, reduced to
         * the threads' ids, subjects and email counts. A negative count, which HEY does not
         * send, reads as zero.
         */
        fun from(stage: WorkflowStageDetail): WorkflowStageView = WorkflowStageView(
            id = stage.id,
            name = stage.name.orEmpty(),
            topics = stage.topics.orEmpty().map { topic ->
                WorkflowStageTopic(
                    stagingId = topic.stagingId,
                    topicId = topic.id,
                    subject = topic.name.orEmpty(),
                    entryCount = (topic.emailsCount ?: 0).coerceAtLeast(0).toLong(),
                )
            },
        )
    }
}

/**
 * Workflows service with the stage view and plain-argument writes on top of the generated
 * surface. Every call is one of the generated operations.
 */
class WorkflowsService(client: HeyClient) : GeneratedWorkflowsService(client) {
    /** The workflows on an account, alphabetically. A null or zero id lists every account's. */
    suspend fun list(accountId: Long?): List<Workflow> =
        list().filter { accountId == null || accountId == 0L || it.accountId == accountId }

    /** A workflow's stages, in position order. */
    suspend fun stages(workflowId: Long): List<WorkflowStage> = get(workflowId).stages.orEmpty()

    /** One stage and the threads on it: what the generated [getStage] answers, as a [WorkflowStageView]. */
    suspend fun stage(workflowId: Long, stageId: Long): WorkflowStageView = WorkflowStageView.from(getStage(workflowId, stageId))

    /** Adds a workflow with one Untitled stage. No account — null or a zero id — leaves HEY to pick your first. */
    suspend fun create(name: String, accountId: Long? = null): Workflow =
        create(CreateWorkflowRequestContent(workflow = WorkflowParams(name), accountId = accountId?.takeIf { it != 0L }))

    /** Renames a workflow. */
    suspend fun update(workflowId: Long, name: String) = update(workflowId, UpdateWorkflowRequestContent(WorkflowParams(name)))

    /** Adds a stage at the end of a workflow. Without a name, HEY names it Untitled. */
    suspend fun createStage(workflowId: Long, name: String? = null): WorkflowStageDetail =
        createStage(workflowId, CreateWorkflowStageRequestContent(name?.takeIf { it.isNotEmpty() }?.let { OptionalWorkflowStageParams(it) }))

    /** Renames a workflow stage. */
    suspend fun updateStage(workflowId: Long, stageId: Long, name: String) =
        updateStage(workflowId, stageId, UpdateWorkflowStageRequestContent(WorkflowStageParams(name)))

    /** Moves a stage to a position among the workflow's stages, counting from 0. */
    suspend fun moveStage(workflowId: Long, stageId: Long, position: Int) =
        moveStage(workflowId, MoveWorkflowStageRequestContent(id = stageId, position = position))

    /** Adds a topic to a workflow, in the stage named or, without one, the first stage. */
    suspend fun stageTopic(topicId: Long, workflowId: Long, stageId: Long? = null) =
        createStaging(topicId, workflowId, CreateWorkflowStagingRequestContent(stageId?.let { OptionalWorkflowStagingPayload(it) }))

    /** Moves a staged topic to another stage of its workflow. */
    suspend fun moveTopicToStage(topicId: Long, workflowId: Long, stageId: Long) =
        moveStaging(topicId, workflowId, MoveWorkflowStagingRequestContent(WorkflowStagingPayload(stageId)))

    /**
     * Moves a staged topic to a position on a stage, counting from 0. The stage may be another of
     * the workflow's stages; [stagingId] is the thread's [WorkflowStageTopic.stagingId].
     */
    suspend fun repositionTopic(workflowId: Long, stageId: Long, stagingId: Long, position: Int) =
        repositionStaging(workflowId, stageId, RepositionWorkflowStagingRequestContent(id = stagingId, position = position))

    /** Takes a topic off a workflow. */
    suspend fun unstageTopic(topicId: Long, workflowId: Long) = deleteStaging(topicId, workflowId)
}
