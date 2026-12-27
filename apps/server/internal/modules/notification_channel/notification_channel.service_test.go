package notification_channel

import (
	"context"
	"errors"
	"testing"
	"time"

	"peekaping/internal/modules/monitor_notification"
	"peekaping/internal/modules/probe_notification"
	"peekaping/internal/modules/workspace"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// MockRepository implements the Repository interface for testing
type MockRepository struct {
	mock.Mock
}

func (m *MockRepository) Create(ctx context.Context, workspaceID workspace.ID, entity *Model) (*Model, error) {
	args := m.Called(ctx, workspaceID, entity)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Model), args.Error(1)
}

func (m *MockRepository) FindByID(ctx context.Context, workspaceID workspace.ID, id string) (*Model, error) {
	args := m.Called(ctx, workspaceID, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Model), args.Error(1)
}

func (m *MockRepository) FindAll(ctx context.Context, workspaceID workspace.ID, page int, limit int, q string) ([]*Model, error) {
	args := m.Called(ctx, workspaceID, page, limit, q)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*Model), args.Error(1)
}

func (m *MockRepository) UpdateFull(ctx context.Context, workspaceID workspace.ID, id string, entity *Model) (*Model, error) {
	args := m.Called(ctx, workspaceID, id, entity)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Model), args.Error(1)
}

func (m *MockRepository) UpdatePartial(ctx context.Context, workspaceID workspace.ID, id string, entity *UpdateModel) error {
	args := m.Called(ctx, workspaceID, id, entity)
	return args.Error(0)
}

func (m *MockRepository) FindByIDAnyWorkspace(ctx context.Context, id string) (*Model, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Model), args.Error(1)
}

func (m *MockRepository) FindAllAnyWorkspace(ctx context.Context, page int, limit int) ([]*Model, error) {
	args := m.Called(ctx, page, limit)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*Model), args.Error(1)
}

func (m *MockRepository) Delete(ctx context.Context, workspaceID workspace.ID, id string) error {
	args := m.Called(ctx, workspaceID, id)
	return args.Error(0)
}

// MockMonitorNotificationService implements the monitor_notification.Service interface for testing
type MockMonitorNotificationService struct {
	mock.Mock
}

func (m *MockMonitorNotificationService) Create(ctx context.Context, monitorID string, notificationID string) (*monitor_notification.Model, error) {
	args := m.Called(ctx, monitorID, notificationID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*monitor_notification.Model), args.Error(1)
}

func (m *MockMonitorNotificationService) FindByID(ctx context.Context, id string) (*monitor_notification.Model, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*monitor_notification.Model), args.Error(1)
}

func (m *MockMonitorNotificationService) Delete(ctx context.Context, id string) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockMonitorNotificationService) FindByMonitorID(ctx context.Context, monitorID string) ([]*monitor_notification.Model, error) {
	args := m.Called(ctx, monitorID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*monitor_notification.Model), args.Error(1)
}

func (m *MockMonitorNotificationService) FindByMonitorIDs(ctx context.Context, monitorIDs []string) (map[string][]*monitor_notification.Model, error) {
	args := m.Called(ctx, monitorIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string][]*monitor_notification.Model), args.Error(1)
}

func (m *MockMonitorNotificationService) DeleteByMonitorID(ctx context.Context, monitorID string) error {
	args := m.Called(ctx, monitorID)
	return args.Error(0)
}

func (m *MockMonitorNotificationService) RequireChannels(context.Context, workspace.ID, []string) error {
	return nil
}

func (m *MockMonitorNotificationService) DeleteByNotificationID(ctx context.Context, notificationID string) error {
	args := m.Called(ctx, notificationID)
	return args.Error(0)
}

// fakeProbeLinks stands in for the probe_notification.Service: it records the channels whose probe
// links were cleared. The methods it doesn't define would panic, since nothing here calls them.
type fakeProbeLinks struct {
	probe_notification.Service
	cleared []string
	err     error
}

func (f *fakeProbeLinks) DeleteByNotificationID(ctx context.Context, notificationID string) error {
	f.cleared = append(f.cleared, notificationID)
	return f.err
}

// Helper function to create a test service
func createTestService(mockRepo *MockRepository, mockMonitorNotificationService *MockMonitorNotificationService) Service {
	logger, _ := zap.NewDevelopment()
	return NewService(mockRepo, mockMonitorNotificationService, &fakeProbeLinks{}, logger.Sugar())
}

func TestServiceImpl_Create(t *testing.T) {
	tests := []struct {
		name          string
		input         *CreateUpdateDto
		mockSetup     func(*MockRepository)
		expectedModel *Model
		expectedError error
	}{
		{
			name: "successful creation",
			input: &CreateUpdateDto{
				Name:      "Test Channel",
				Type:      "email",
				Active:    true,
				IsDefault: false,
				Config:    "config-string",
			},
			mockSetup: func(mr *MockRepository) {
				expectedModel := &Model{
					ID:        "test-id",
					Name:      "Test Channel",
					Type:      "email",
					Active:    true,
					IsDefault: false,
					Config:    stringPtr("config-string"),
					CreatedAt: time.Now(),
					UpdatedAt: time.Now(),
				}
				mr.On("Create", mock.Anything, testWorkspace, mock.MatchedBy(func(model *Model) bool {
					return model.Name == "Test Channel" &&
						model.Type == "email" &&
						model.Active == true &&
						model.IsDefault == false &&
						*model.Config == "config-string"
				})).Return(expectedModel, nil)
			},
			expectedModel: &Model{
				ID:        "test-id",
				Name:      "Test Channel",
				Type:      "email",
				Active:    true,
				IsDefault: false,
				Config:    stringPtr("config-string"),
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			expectedError: nil,
		},
		{
			name: "repository error",
			input: &CreateUpdateDto{
				Name:      "Test Channel",
				Type:      "email",
				Active:    true,
				IsDefault: false,
				Config:    "config-string",
			},
			mockSetup: func(mr *MockRepository) {
				mr.On("Create", mock.Anything, testWorkspace, mock.Anything).Return(nil, errors.New("repository error"))
			},
			expectedModel: nil,
			expectedError: errors.New("repository error"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockRepository{}
			mockMonitorNotificationService := &MockMonitorNotificationService{}
			service := createTestService(mockRepo, mockMonitorNotificationService)

			tt.mockSetup(mockRepo)

			ctx := context.Background()
			result, err := service.Create(ctx, testWorkspace, tt.input)

			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, tt.expectedError.Error(), err.Error())
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, result)
				assert.Equal(t, tt.expectedModel.Name, result.Name)
				assert.Equal(t, tt.expectedModel.Type, result.Type)
				assert.Equal(t, tt.expectedModel.Active, result.Active)
				assert.Equal(t, tt.expectedModel.IsDefault, result.IsDefault)
			}

			mockRepo.AssertExpectations(t)
		})
	}
}

func TestServiceImpl_FindByID(t *testing.T) {
	tests := []struct {
		name          string
		id            string
		mockSetup     func(*MockRepository)
		expectedModel *Model
		expectedError error
	}{
		{
			name: "successful find",
			id:   "test-id",
			mockSetup: func(mr *MockRepository) {
				expectedModel := &Model{
					ID:        "test-id",
					Name:      "Test Channel",
					Type:      "email",
					Active:    true,
					IsDefault: false,
					Config:    stringPtr("config-string"),
				}
				mr.On("FindByID", mock.Anything, testWorkspace, "test-id").Return(expectedModel, nil)
			},
			expectedModel: &Model{
				ID:        "test-id",
				Name:      "Test Channel",
				Type:      "email",
				Active:    true,
				IsDefault: false,
				Config:    stringPtr("config-string"),
			},
			expectedError: nil,
		},
		{
			name: "repository error",
			id:   "test-id",
			mockSetup: func(mr *MockRepository) {
				mr.On("FindByID", mock.Anything, testWorkspace, "test-id").Return(nil, errors.New("not found"))
			},
			expectedModel: nil,
			expectedError: errors.New("not found"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockRepository{}
			mockMonitorNotificationService := &MockMonitorNotificationService{}
			service := createTestService(mockRepo, mockMonitorNotificationService)

			tt.mockSetup(mockRepo)

			ctx := context.Background()
			result, err := service.FindByID(ctx, testWorkspace, tt.id)

			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, tt.expectedError.Error(), err.Error())
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedModel, result)
			}

			mockRepo.AssertExpectations(t)
		})
	}
}

func TestServiceImpl_FindAll(t *testing.T) {
	tests := []struct {
		name           string
		page           int
		limit          int
		query          string
		mockSetup      func(*MockRepository)
		expectedModels []*Model
		expectedError  error
	}{
		{
			name:  "successful find all",
			page:  1,
			limit: 10,
			query: "test",
			mockSetup: func(mr *MockRepository) {
				expectedModels := []*Model{
					{
						ID:        "test-id-1",
						Name:      "Test Channel 1",
						Type:      "email",
						Active:    true,
						IsDefault: false,
						Config:    stringPtr("config-1"),
					},
					{
						ID:        "test-id-2",
						Name:      "Test Channel 2",
						Type:      "slack",
						Active:    true,
						IsDefault: true,
						Config:    stringPtr("config-2"),
					},
				}
				mr.On("FindAll", mock.Anything, testWorkspace, 1, 10, "test").Return(expectedModels, nil)
			},
			expectedModels: []*Model{
				{
					ID:        "test-id-1",
					Name:      "Test Channel 1",
					Type:      "email",
					Active:    true,
					IsDefault: false,
					Config:    stringPtr("config-1"),
				},
				{
					ID:        "test-id-2",
					Name:      "Test Channel 2",
					Type:      "slack",
					Active:    true,
					IsDefault: true,
					Config:    stringPtr("config-2"),
				},
			},
			expectedError: nil,
		},
		{
			name:  "repository error",
			page:  1,
			limit: 10,
			query: "test",
			mockSetup: func(mr *MockRepository) {
				mr.On("FindAll", mock.Anything, testWorkspace, 1, 10, "test").Return(nil, errors.New("repository error"))
			},
			expectedModels: nil,
			expectedError:  errors.New("repository error"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockRepository{}
			mockMonitorNotificationService := &MockMonitorNotificationService{}
			service := createTestService(mockRepo, mockMonitorNotificationService)

			tt.mockSetup(mockRepo)

			ctx := context.Background()
			result, err := service.FindAll(ctx, testWorkspace, tt.page, tt.limit, tt.query)

			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, tt.expectedError.Error(), err.Error())
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedModels, result)
			}

			mockRepo.AssertExpectations(t)
		})
	}
}

func TestServiceImpl_UpdateFull(t *testing.T) {
	tests := []struct {
		name          string
		id            string
		input         *CreateUpdateDto
		mockSetup     func(*MockRepository)
		expectedModel *Model
		expectedError error
	}{
		{
			name: "successful update",
			id:   "test-id",
			input: &CreateUpdateDto{
				Name:      "Updated Channel",
				Type:      "webhook",
				Active:    false,
				IsDefault: true,
				Config:    "updated-config",
			},
			mockSetup: func(mr *MockRepository) {
				mr.On("UpdateFull", mock.Anything, testWorkspace, "test-id", mock.MatchedBy(func(model *Model) bool {
					return model.ID == "test-id" &&
						model.Name == "Updated Channel" &&
						model.Type == "webhook" &&
						model.Active == false &&
						model.IsDefault == true &&
						model.Events == nil &&
						*model.Config == "updated-config"
				})).Return(&Model{
					ID: "test-id", Name: "Updated Channel", Type: "webhook", IsDefault: true,
					Config: stringPtr("updated-config"), Events: []string{"down"},
				}, nil)
			},
			expectedModel: &Model{
				ID:        "test-id",
				Name:      "Updated Channel",
				Events:    []string{"down"},
				Type:      "webhook",
				Active:    false,
				IsDefault: true,
				Config:    stringPtr("updated-config"),
			},
			expectedError: nil,
		},
		{
			name: "repository error",
			id:   "test-id",
			input: &CreateUpdateDto{
				Name:      "Updated Channel",
				Type:      "webhook",
				Active:    false,
				IsDefault: true,
				Config:    "updated-config",
			},
			mockSetup: func(mr *MockRepository) {
				mr.On("UpdateFull", mock.Anything, testWorkspace, "test-id", mock.Anything).Return(nil, errors.New("update failed"))
			},
			expectedModel: nil,
			expectedError: errors.New("update failed"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockRepository{}
			mockMonitorNotificationService := &MockMonitorNotificationService{}
			service := createTestService(mockRepo, mockMonitorNotificationService)

			tt.mockSetup(mockRepo)

			ctx := context.Background()
			result, err := service.UpdateFull(ctx, testWorkspace, tt.id, tt.input)
			mockRepo.AssertNotCalled(t, "FindByID", mock.Anything, testWorkspace, tt.id)

			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, tt.expectedError.Error(), err.Error())
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedModel.ID, result.ID)
				assert.Equal(t, tt.expectedModel.Name, result.Name)
				assert.Equal(t, tt.expectedModel.Type, result.Type)
				assert.Equal(t, tt.expectedModel.Active, result.Active)
				assert.Equal(t, tt.expectedModel.IsDefault, result.IsDefault)
				assert.Equal(t, tt.expectedModel.Events, result.Events)
				assert.Equal(t, *tt.expectedModel.Config, *result.Config)
			}

			mockRepo.AssertExpectations(t)
		})
	}
}

func TestServiceImpl_UpdatePartial(t *testing.T) {
	tests := []struct {
		name          string
		id            string
		input         *PartialUpdateDto
		mockSetup     func(*MockRepository)
		expectedModel *Model
		expectedError error
	}{
		{
			name: "successful partial update",
			id:   "test-id",
			input: &PartialUpdateDto{
				Name:      stringPtr("Partially Updated Channel"),
				Type:      stringPtr("email"),
				Active:    boolPtr(true),
				IsDefault: boolPtr(false),
				Config:    stringPtr("partial-config"),
			},
			mockSetup: func(mr *MockRepository) {
				mr.On("UpdatePartial", mock.Anything, testWorkspace, "test-id", mock.MatchedBy(func(model *UpdateModel) bool {
					return *model.ID == "test-id" &&
						*model.Name == "Partially Updated Channel" &&
						*model.Type == "email" &&
						*model.Active == true &&
						*model.IsDefault == false &&
						*model.Config == "partial-config"
				})).Return(nil)

				updatedModel := &Model{
					ID:        "test-id",
					Name:      "Partially Updated Channel",
					Type:      "email",
					Active:    true,
					IsDefault: false,
					Config:    stringPtr("partial-config"),
				}
				mr.On("FindByID", mock.Anything, testWorkspace, "test-id").Return(updatedModel, nil)
			},
			expectedModel: &Model{
				ID:        "test-id",
				Name:      "Partially Updated Channel",
				Type:      "email",
				Active:    true,
				IsDefault: false,
				Config:    stringPtr("partial-config"),
			},
			expectedError: nil,
		},
		{
			name: "omitted fields are not updated",
			id:   "test-id",
			input: &PartialUpdateDto{
				Name: stringPtr("Renamed Channel"),
			},
			mockSetup: func(mr *MockRepository) {
				mr.On("UpdatePartial", mock.Anything, testWorkspace, "test-id", mock.MatchedBy(func(model *UpdateModel) bool {
					return *model.Name == "Renamed Channel" &&
						model.Type == nil &&
						model.Active == nil &&
						model.IsDefault == nil &&
						model.Config == nil
				})).Return(nil)

				mr.On("FindByID", mock.Anything, testWorkspace, "test-id").Return(&Model{ID: "test-id", Name: "Renamed Channel"}, nil)
			},
			expectedModel: &Model{ID: "test-id", Name: "Renamed Channel"},
			expectedError: nil,
		},
		{
			name: "active only leaves every other field nil",
			id:   "test-id",
			input: &PartialUpdateDto{
				Active: boolPtr(false),
			},
			mockSetup: func(mr *MockRepository) {
				mr.On("UpdatePartial", mock.Anything, testWorkspace, "test-id", mock.MatchedBy(func(model *UpdateModel) bool {
					return model.Active != nil && *model.Active == false &&
						model.Name == nil &&
						model.Type == nil &&
						model.IsDefault == nil &&
						model.Config == nil
				})).Return(nil)

				mr.On("FindByID", mock.Anything, testWorkspace, "test-id").Return(&Model{ID: "test-id", Name: "Alerts", Type: "email", Active: false}, nil)
			},
			expectedModel: &Model{ID: "test-id", Name: "Alerts", Type: "email", Active: false},
			expectedError: nil,
		},
		{
			name: "update error",
			id:   "test-id",
			input: &PartialUpdateDto{
				Name:      stringPtr("Partially Updated Channel"),
				Type:      stringPtr("email"),
				Active:    boolPtr(true),
				IsDefault: boolPtr(false),
				Config:    stringPtr("partial-config"),
			},
			mockSetup: func(mr *MockRepository) {
				mr.On("UpdatePartial", mock.Anything, testWorkspace, "test-id", mock.Anything).Return(errors.New("update failed"))
			},
			expectedModel: nil,
			expectedError: errors.New("update failed"),
		},
		{
			name: "find after update error",
			id:   "test-id",
			input: &PartialUpdateDto{
				Name:      stringPtr("Partially Updated Channel"),
				Type:      stringPtr("email"),
				Active:    boolPtr(true),
				IsDefault: boolPtr(false),
				Config:    stringPtr("partial-config"),
			},
			mockSetup: func(mr *MockRepository) {
				mr.On("UpdatePartial", mock.Anything, testWorkspace, "test-id", mock.Anything).Return(nil)
				mr.On("FindByID", mock.Anything, testWorkspace, "test-id").Return(nil, errors.New("find failed"))
			},
			expectedModel: nil,
			expectedError: errors.New("find failed"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockRepository{}
			mockMonitorNotificationService := &MockMonitorNotificationService{}
			service := createTestService(mockRepo, mockMonitorNotificationService)

			tt.mockSetup(mockRepo)

			ctx := context.Background()
			result, err := service.UpdatePartial(ctx, testWorkspace, tt.id, tt.input)

			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, tt.expectedError.Error(), err.Error())
				assert.Nil(t, result)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedModel, result)
			}

			mockRepo.AssertExpectations(t)
		})
	}
}

func TestServiceImpl_Delete(t *testing.T) {
	tests := []struct {
		name          string
		id            string
		mockSetup     func(*MockRepository, *MockMonitorNotificationService)
		expectedError error
	}{
		{
			name: "successful delete with cascade",
			id:   "test-id",
			mockSetup: func(mr *MockRepository, mns *MockMonitorNotificationService) {
				mr.On("Delete", mock.Anything, testWorkspace, "test-id").Return(nil)
				mns.On("DeleteByNotificationID", mock.Anything, "test-id").Return(nil)
			},
			expectedError: nil,
		},
		{
			name: "repository delete error",
			id:   "test-id",
			mockSetup: func(mr *MockRepository, mns *MockMonitorNotificationService) {
				mr.On("Delete", mock.Anything, testWorkspace, "test-id").Return(errors.New("delete failed"))
			},
			expectedError: errors.New("delete failed"),
		},
		{
			name: "successful delete with cascade error (should not fail)",
			id:   "test-id",
			mockSetup: func(mr *MockRepository, mns *MockMonitorNotificationService) {
				mr.On("Delete", mock.Anything, testWorkspace, "test-id").Return(nil)
				mns.On("DeleteByNotificationID", mock.Anything, "test-id").Return(errors.New("cascade delete failed"))
			},
			expectedError: nil, // The channel is gone, so the failure is only logged
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockRepository{}
			mockMonitorNotificationService := &MockMonitorNotificationService{}
			service := createTestService(mockRepo, mockMonitorNotificationService)

			tt.mockSetup(mockRepo, mockMonitorNotificationService)

			ctx := context.Background()
			err := service.Delete(ctx, testWorkspace, tt.id)

			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, tt.expectedError.Error(), err.Error())
			} else {
				assert.NoError(t, err)
			}

			mockRepo.AssertExpectations(t)
			mockMonitorNotificationService.AssertExpectations(t)
		})
	}
}

func TestServiceImpl_DeleteLogsCascadeFailure(t *testing.T) {
	mockRepo := &MockRepository{}
	mockMonitorNotificationService := &MockMonitorNotificationService{}
	mockRepo.On("Delete", mock.Anything, testWorkspace, "test-id").Return(nil)
	mockMonitorNotificationService.On("DeleteByNotificationID", mock.Anything, "test-id").Return(errors.New("cascade delete failed"))
	core, logs := observer.New(zap.WarnLevel)
	service := NewService(mockRepo, mockMonitorNotificationService, &fakeProbeLinks{}, zap.New(core).Sugar())

	err := service.Delete(context.Background(), testWorkspace, "test-id")

	// Links left behind are skipped when notifications are sent
	assert.NoError(t, err)
	require.Equal(t, 1, logs.Len())
	entry := logs.All()[0]
	assert.Equal(t, "Failed to delete the deleted notification channel's monitor links", entry.Message)
	assert.Equal(t, map[string]any{"id": "test-id", "error": "cascade delete failed"}, entry.ContextMap())
}

func TestServiceImpl_DeleteClearsTheChannelsProbeLinks(t *testing.T) {
	mockRepo := &MockRepository{}
	mockMonitorNotificationService := &MockMonitorNotificationService{}
	mockRepo.On("Delete", mock.Anything, testWorkspace, "test-id").Return(nil)
	mockMonitorNotificationService.On("DeleteByNotificationID", mock.Anything, "test-id").Return(nil)
	probeLinks := &fakeProbeLinks{}
	service := NewService(mockRepo, mockMonitorNotificationService, probeLinks, zap.NewNop().Sugar())

	require.NoError(t, service.Delete(context.Background(), testWorkspace, "test-id"))

	assert.Equal(t, []string{"test-id"}, probeLinks.cleared)
}

func TestServiceImpl_DeleteLeavesProbeLinksWhenTheChannelIsNotDeleted(t *testing.T) {
	mockRepo := &MockRepository{}
	mockRepo.On("Delete", mock.Anything, testWorkspace, "test-id").Return(errors.New("delete failed"))
	probeLinks := &fakeProbeLinks{}
	service := NewService(mockRepo, &MockMonitorNotificationService{}, probeLinks, zap.NewNop().Sugar())

	require.EqualError(t, service.Delete(context.Background(), testWorkspace, "test-id"), "delete failed")

	assert.Empty(t, probeLinks.cleared)
}

func TestServiceImpl_DeleteLogsProbeLinkFailure(t *testing.T) {
	mockRepo := &MockRepository{}
	mockMonitorNotificationService := &MockMonitorNotificationService{}
	mockRepo.On("Delete", mock.Anything, testWorkspace, "test-id").Return(nil)
	mockMonitorNotificationService.On("DeleteByNotificationID", mock.Anything, "test-id").Return(nil)
	core, logs := observer.New(zap.WarnLevel)
	probeLinks := &fakeProbeLinks{err: errors.New("cascade delete failed")}
	service := NewService(mockRepo, mockMonitorNotificationService, probeLinks, zap.New(core).Sugar())

	err := service.Delete(context.Background(), testWorkspace, "test-id")

	// The channel is gone, and its links are skipped when notifying
	assert.NoError(t, err)
	require.Equal(t, 1, logs.Len())
	entry := logs.All()[0]
	assert.Equal(t, "Failed to delete the deleted notification channel's probe links", entry.Message)
	assert.Equal(t, map[string]any{"id": "test-id", "error": "cascade delete failed"}, entry.ContextMap())
}

func TestNewService(t *testing.T) {
	mockRepo := &MockRepository{}
	mockMonitorNotificationService := &MockMonitorNotificationService{}
	probeLinks := &fakeProbeLinks{}
	logger, _ := zap.NewDevelopment()

	service := NewService(mockRepo, mockMonitorNotificationService, probeLinks, logger.Sugar())

	assert.NotNil(t, service)
	assert.IsType(t, &ServiceImpl{}, service)

	serviceImpl := service.(*ServiceImpl)
	assert.Equal(t, mockRepo, serviceImpl.repository)
	assert.Equal(t, mockMonitorNotificationService, serviceImpl.monitorNotificationService)
	assert.Equal(t, probeLinks, serviceImpl.probeNotificationService)
	assert.NotNil(t, serviceImpl.logger)
}

// Helper function to create string pointers
func stringPtr(s string) *string {
	return &s
}

// Helper function to create bool pointers
func boolPtr(b bool) *bool {
	return &b
}
