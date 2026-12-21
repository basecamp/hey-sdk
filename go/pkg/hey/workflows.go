package hey

import (
	"context"
	"fmt"
	"math"

	"github.com/basecamp/hey-sdk/go/pkg/generated"
)

// WorkflowsService handles workflows — kanban-style boards of threads.
type WorkflowsService struct {
	client *Client
}

// NewWorkflowsService creates a new WorkflowsService.
func NewWorkflowsService(client *Client) *WorkflowsService {
	return &WorkflowsService{client: client}
}

// WorkflowStageTopic is a thread on a workflow stage.
// StagingID identifies the workflow membership; TopicID identifies the email thread.
type WorkflowStageTopic struct {
	StagingID  int64  `json:"staging_id"`
	TopicID    int64  `json:"topic_id"`
	Subject    string `json:"subject"`
	EntryCount int    `json:"entry_count"`
}

// WorkflowStageView is a workflow stage and the threads on it.
type WorkflowStageView struct {
	ID     int64                `json:"id"`
	Name   string               `json:"name"`
	Topics []WorkflowStageTopic `json:"topics"`
}

// List returns the workflows on an account, alphabetically. An accountID of zero returns the
// workflows on every account you can reach.
func (s *WorkflowsService) List(ctx context.Context, accountID int64) (result []generated.Workflow, err error) {
	op := OperationInfo{
		Service: "Workflows", Operation: "ListWorkflows",
		ResourceType: "workflow", IsMutation: false, ResourceID: accountID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().ListWorkflowsWithResponse(ctx)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without a workflow list", resp.StatusCode())))
		}
		result = make([]generated.Workflow, 0, len(*resp.JSON200))
		for _, workflow := range *resp.JSON200 {
			if accountID == 0 || workflow.AccountId == accountID {
				result = append(result, workflow)
			}
		}
		return nil
	})
	return result, err
}

// Get returns a workflow with its stages in position order.
func (s *WorkflowsService) Get(ctx context.Context, workflowID int64) (result *generated.Workflow, err error) {
	op := OperationInfo{
		Service: "Workflows", Operation: "GetWorkflow",
		ResourceType: "workflow", IsMutation: false, ResourceID: workflowID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetWorkflowWithResponse(ctx, workflowID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

// Stages returns a workflow's stages in position order.
func (s *WorkflowsService) Stages(ctx context.Context, workflowID int64) ([]generated.WorkflowStage, error) {
	workflow, err := s.Get(ctx, workflowID)
	if err != nil || workflow == nil {
		return nil, err
	}
	return workflow.Stages, nil
}

// GetStage reads the threads in one workflow stage, in the order the stage shows them.
// EntryCount is the thread's email count; HEY counts its notes separately.
func (s *WorkflowsService) GetStage(ctx context.Context, workflowID, stageID int64) (result *WorkflowStageView, err error) {
	op := OperationInfo{Service: "Workflows", Operation: "GetWorkflowStage", ResourceType: "workflow_stage", IsMutation: false, ResourceID: stageID}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetWorkflowStageWithResponse(ctx, workflowID, stageID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without workflow stage %d", resp.StatusCode(), stageID)))
		}
		result = workflowStageView(resp.JSON200)
		return nil
	})
	return result, err
}

// GetStageDetail reads one workflow stage and its threads as HEY answers them: each thread
// with its creator, contacts, latest entry and counts, in the order the stage shows them.
func (s *WorkflowsService) GetStageDetail(ctx context.Context, workflowID, stageID int64) (result *generated.WorkflowStageDetail, err error) {
	op := OperationInfo{Service: "Workflows", Operation: "GetWorkflowStage", ResourceType: "workflow_stage", IsMutation: false, ResourceID: stageID}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().GetWorkflowStageWithResponse(ctx, workflowID, stageID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without workflow stage %d", resp.StatusCode(), stageID)))
		}
		result = resp.JSON200
		return nil
	})
	return result, err
}

func workflowStageView(stage *generated.WorkflowStageDetail) *WorkflowStageView {
	return &WorkflowStageView{
		ID:   stage.Id,
		Name: stage.Name,
		Topics: mapSlice(stage.Topics, func(topic generated.StagedTopic) WorkflowStageTopic {
			return WorkflowStageTopic{
				StagingID:  topic.StagingId,
				TopicID:    topic.Id,
				Subject:    topic.Name,
				EntryCount: int(topic.EmailsCount),
			}
		}),
	}
}

// Create adds a workflow with one Untitled stage and returns it. An accountID of zero leaves
// the server to pick your first account.
func (s *WorkflowsService) Create(ctx context.Context, name string, accountID int64) (result *generated.Workflow, err error) {
	op := OperationInfo{
		Service: "Workflows", Operation: "CreateWorkflow",
		ResourceType: "workflow", IsMutation: true, ResourceID: accountID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.CreateWorkflowJSONRequestBody{AccountId: accountID, Workflow: generated.WorkflowParams{Name: name}}
		resp, rerr := s.client.genClient().CreateWorkflowWithResponse(ctx, body)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON201 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the new workflow", resp.StatusCode())))
		}
		result = resp.JSON201
		return nil
	})
	return result, err
}

// Update renames a workflow.
func (s *WorkflowsService) Update(ctx context.Context, workflowID int64, name string) error {
	op := OperationInfo{
		Service: "Workflows", Operation: "UpdateWorkflow",
		ResourceType: "workflow", IsMutation: true, ResourceID: workflowID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateWorkflowJSONRequestBody{Workflow: generated.WorkflowParams{Name: name}}
		resp, err := s.client.genClient().UpdateWorkflowWithResponse(ctx, workflowID, body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// Delete throws a workflow and its stages away. The threads on it are left alone.
func (s *WorkflowsService) Delete(ctx context.Context, workflowID int64) error {
	op := OperationInfo{
		Service: "Workflows", Operation: "DeleteWorkflow",
		ResourceType: "workflow", IsMutation: true, ResourceID: workflowID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteWorkflowWithResponse(ctx, workflowID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// CreateStage adds a stage at the end of a workflow and returns it. An empty name leaves the
// server to name it Untitled.
func (s *WorkflowsService) CreateStage(ctx context.Context, workflowID int64, name string) (result *generated.WorkflowStageDetail, err error) {
	op := OperationInfo{
		Service: "Workflows", Operation: "CreateWorkflowStage",
		ResourceType: "workflow_stage", IsMutation: true, ResourceID: workflowID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		var body generated.CreateWorkflowStageJSONRequestBody
		if name != "" {
			body.WorkflowStage = &generated.OptionalWorkflowStageParams{Name: name}
		}
		resp, rerr := s.client.genClient().CreateWorkflowStageWithResponse(ctx, workflowID, body)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON201 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without the new stage", resp.StatusCode())))
		}
		result = resp.JSON201
		return nil
	})
	return result, err
}

// UpdateStage renames a workflow stage.
func (s *WorkflowsService) UpdateStage(ctx context.Context, workflowID, stageID int64, name string) error {
	op := OperationInfo{
		Service: "Workflows", Operation: "UpdateWorkflowStage",
		ResourceType: "workflow_stage", IsMutation: true, ResourceID: stageID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.UpdateWorkflowStageJSONRequestBody{WorkflowStage: generated.WorkflowStageParams{Name: name}}
		resp, err := s.client.genClient().UpdateWorkflowStageWithResponse(ctx, workflowID, stageID, body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// DeleteStage removes a workflow stage. The threads on it leave the workflow.
func (s *WorkflowsService) DeleteStage(ctx context.Context, workflowID, stageID int64) error {
	op := OperationInfo{
		Service: "Workflows", Operation: "DeleteWorkflowStage",
		ResourceType: "workflow_stage", IsMutation: true, ResourceID: stageID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteWorkflowStageWithResponse(ctx, workflowID, stageID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// MaxWorkflowPosition is the furthest position a stage or a staged topic can be moved to.
const MaxWorkflowPosition = math.MaxInt32

// MoveStage moves a stage to a position among the workflow's stages, counting from 0 up to
// MaxWorkflowPosition.
func (s *WorkflowsService) MoveStage(ctx context.Context, workflowID, stageID int64, position int) error {
	op := OperationInfo{
		Service: "Workflows", Operation: "MoveWorkflowStage",
		ResourceType: "workflow_stage", IsMutation: true, ResourceID: stageID,
	}
	if position < 0 || position > MaxWorkflowPosition {
		return ErrUsage(fmt.Sprintf("stage position must be between 0 and %d, got %d", MaxWorkflowPosition, position))
	}
	wirePosition := int32(position)
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.MoveWorkflowStageJSONRequestBody{Id: stageID, Position: wirePosition}
		resp, err := s.client.genClient().MoveWorkflowStageWithResponse(ctx, workflowID, body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// ClearStage takes every thread you can reach off a workflow stage.
func (s *WorkflowsService) ClearStage(ctx context.Context, workflowID, stageID int64) error {
	op := OperationInfo{
		Service: "Workflows", Operation: "ClearWorkflowStage",
		ResourceType: "workflow_stage", IsMutation: true, ResourceID: stageID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().ClearWorkflowStageWithResponse(ctx, workflowID, stageID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// TopicWorkflows returns the workflows a topic is on, most recently added first, each with the
// stage the topic is on.
func (s *WorkflowsService) TopicWorkflows(ctx context.Context, topicID int64) (result []generated.TopicWorkflow, err error) {
	op := OperationInfo{
		Service: "Workflows", Operation: "ListTopicWorkflows",
		ResourceType: "workflow", IsMutation: false, ResourceID: topicID,
	}
	err = s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, rerr := s.client.genClient().ListTopicWorkflowsWithResponse(ctx, topicID)
		if rerr != nil {
			return rerr
		}
		if cerr := CheckResponse(resp.HTTPResponse); cerr != nil {
			return cerr
		}
		if resp.JSON200 == nil {
			return answerError(resp.HTTPResponse, ErrAPI(resp.StatusCode(), fmt.Sprintf("HEY answered HTTP %d without topic %d's workflows", resp.StatusCode(), topicID)))
		}
		result = *resp.JSON200
		return nil
	})
	return result, err
}

// StageTopic adds a topic to a workflow, in the given stage or, with a stageID of zero, the
// first stage. A topic already in the workflow stays where it is.
func (s *WorkflowsService) StageTopic(ctx context.Context, topicID, workflowID, stageID int64) error {
	op := OperationInfo{
		Service: "Workflows", Operation: "CreateWorkflowStaging",
		ResourceType: "workflow_staging", IsMutation: true, ResourceID: topicID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		var body generated.CreateWorkflowStagingJSONRequestBody
		if stageID != 0 {
			body.WorkflowStaging = &generated.OptionalWorkflowStagingPayload{WorkflowStageId: stageID}
		}
		resp, err := s.client.genClient().CreateWorkflowStagingWithResponse(ctx, topicID, workflowID, body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// MoveTopic moves a staged topic to another stage of its workflow.
func (s *WorkflowsService) MoveTopic(ctx context.Context, topicID, workflowID, stageID int64) error {
	op := OperationInfo{
		Service: "Workflows", Operation: "MoveWorkflowStaging",
		ResourceType: "workflow_staging", IsMutation: true, ResourceID: topicID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.MoveWorkflowStagingJSONRequestBody{WorkflowStaging: generated.WorkflowStagingPayload{WorkflowStageId: stageID}}
		resp, err := s.client.genClient().MoveWorkflowStagingWithResponse(ctx, topicID, workflowID, body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// RepositionTopic moves a staged topic to a position on a stage, counting from 0 up to
// MaxWorkflowPosition. The stage may be another of the workflow's stages. stagingID is the
// thread's StagingID on its stage.
func (s *WorkflowsService) RepositionTopic(ctx context.Context, workflowID, stageID, stagingID int64, position int) error {
	op := OperationInfo{
		Service: "Workflows", Operation: "RepositionWorkflowStaging",
		ResourceType: "workflow_staging", IsMutation: true, ResourceID: stagingID,
	}
	if position < 0 || position > MaxWorkflowPosition {
		return ErrUsage(fmt.Sprintf("thread position must be between 0 and %d, got %d", MaxWorkflowPosition, position))
	}
	wirePosition := int32(position)
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		body := generated.RepositionWorkflowStagingJSONRequestBody{Id: stagingID, Position: wirePosition}
		resp, err := s.client.genClient().RepositionWorkflowStagingWithResponse(ctx, workflowID, stageID, body)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}

// UnstageTopic takes a topic off a workflow.
func (s *WorkflowsService) UnstageTopic(ctx context.Context, topicID, workflowID int64) error {
	op := OperationInfo{
		Service: "Workflows", Operation: "DeleteWorkflowStaging",
		ResourceType: "workflow_staging", IsMutation: true, ResourceID: topicID,
	}
	return s.client.instrument(ctx, op, func(ctx context.Context) error {
		resp, err := s.client.genClient().DeleteWorkflowStagingWithResponse(ctx, topicID, workflowID)
		if err != nil {
			return err
		}
		return CheckResponse(resp.HTTPResponse)
	})
}
