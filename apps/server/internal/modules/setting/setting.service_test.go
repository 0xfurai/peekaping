package setting

import (
	"context"
	"errors"
	"peekaping/internal/modules/shared"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.uber.org/zap"
)

// MockRepository is a mock implementation of the Repository interface
type MockRepository struct {
	mock.Mock
}

func (m *MockRepository) GetByKey(ctx context.Context, key string) (*Model, error) {
	args := m.Called(ctx, key)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Model), args.Error(1)
}

func (m *MockRepository) SetByKey(ctx context.Context, key string, entity *Model) (*Model, error) {
	args := m.Called(ctx, key, entity)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Model), args.Error(1)
}

func (m *MockRepository) CreateIfAbsent(ctx context.Context, key string, entity *Model) (*Model, error) {
	args := m.Called(ctx, key, entity)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*Model), args.Error(1)
}

func (m *MockRepository) DeleteByKey(ctx context.Context, key string) error {
	args := m.Called(ctx, key)
	return args.Error(0)
}

func TestNewService(t *testing.T) {
	mockRepo := &MockRepository{}
	logger := zap.NewNop().Sugar()

	service := NewService(mockRepo, logger)

	assert.NotNil(t, service)
	assert.IsType(t, &ServiceImpl{}, service)

	impl := service.(*ServiceImpl)
	assert.Equal(t, mockRepo, impl.repository)
	assert.NotNil(t, impl.logger)
}

func TestServiceImpl_GetByKey(t *testing.T) {
	tests := []struct {
		name          string
		key           string
		mockReturn    *Model
		mockError     error
		expectedModel *Model
		expectedError error
	}{
		{
			name: "successful get",
			key:  "test_key",
			mockReturn: &Model{
				ID:        "1",
				Key:       "test_key",
				Value:     "test_value",
				Type:      "string",
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			mockError: nil,
			expectedModel: &Model{
				ID:        "1",
				Key:       "test_key",
				Value:     "test_value",
				Type:      "string",
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			expectedError: nil,
		},
		{
			name:          "not found",
			key:           "non_existent_key",
			mockReturn:    nil,
			mockError:     nil,
			expectedModel: nil,
			expectedError: nil,
		},
		{
			name:          "repository error",
			key:           "test_key",
			mockReturn:    nil,
			mockError:     errors.New("database error"),
			expectedModel: nil,
			expectedError: errors.New("database error"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockRepository{}
			logger := zap.NewNop().Sugar()
			service := NewService(mockRepo, logger)

			mockRepo.On("GetByKey", mock.Anything, tt.key).Return(tt.mockReturn, tt.mockError)

			result, err := service.GetByKey(context.Background(), tt.key)

			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, tt.expectedError.Error(), err.Error())
			} else {
				assert.NoError(t, err)
			}

			if tt.expectedModel != nil {
				assert.NotNil(t, result)
				assert.Equal(t, tt.expectedModel.Key, result.Key)
				assert.Equal(t, tt.expectedModel.Value, result.Value)
				assert.Equal(t, tt.expectedModel.Type, result.Type)
			} else {
				assert.Nil(t, result)
			}

			mockRepo.AssertExpectations(t)
		})
	}
}

func TestServiceImpl_SetByKey(t *testing.T) {
	tests := []struct {
		name          string
		key           string
		dto           *Model
		mockReturn    *Model
		mockError     error
		expectedModel *Model
		expectedError error
	}{
		{
			name: "successful set",
			key:  "test_key",
			dto: &Model{
				Value: "new_value",
				Type:  "string",
			},
			mockReturn: &Model{
				ID:        "1",
				Key:       "test_key",
				Value:     "new_value",
				Type:      "string",
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			mockError: nil,
			expectedModel: &Model{
				ID:        "1",
				Key:       "test_key",
				Value:     "new_value",
				Type:      "string",
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			expectedError: nil,
		},
		{
			name: "repository error",
			key:  "test_key",
			dto: &Model{
				Value: "new_value",
				Type:  "string",
			},
			mockReturn:    nil,
			mockError:     errors.New("database error"),
			expectedModel: nil,
			expectedError: errors.New("database error"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockRepository{}
			logger := zap.NewNop().Sugar()
			service := NewService(mockRepo, logger)

			mockRepo.On("SetByKey", mock.Anything, tt.key, tt.dto).Return(tt.mockReturn, tt.mockError)

			result, err := service.SetByKey(context.Background(), tt.key, tt.dto)

			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, tt.expectedError.Error(), err.Error())
			} else {
				assert.NoError(t, err)
			}

			if tt.expectedModel != nil {
				assert.NotNil(t, result)
				assert.Equal(t, tt.expectedModel.Key, result.Key)
				assert.Equal(t, tt.expectedModel.Value, result.Value)
				assert.Equal(t, tt.expectedModel.Type, result.Type)
			} else {
				assert.Nil(t, result)
			}

			mockRepo.AssertExpectations(t)
		})
	}
}

func TestServiceImpl_DeleteByKey(t *testing.T) {
	tests := []struct {
		name          string
		key           string
		mockError     error
		expectedError error
	}{
		{
			name:          "successful delete",
			key:           "test_key",
			mockError:     nil,
			expectedError: nil,
		},
		{
			name:          "repository error",
			key:           "test_key",
			mockError:     errors.New("database error"),
			expectedError: errors.New("database error"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockRepository{}
			logger := zap.NewNop().Sugar()
			service := NewService(mockRepo, logger)

			mockRepo.On("DeleteByKey", mock.Anything, tt.key).Return(tt.mockError)

			err := service.DeleteByKey(context.Background(), tt.key)

			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, tt.expectedError.Error(), err.Error())
			} else {
				assert.NoError(t, err)
			}

			mockRepo.AssertExpectations(t)
		})
	}
}

func TestServiceImpl_InitializeSettings(t *testing.T) {
	isSecret := func(dto *Model) bool { return len(dto.Value) == 64 && dto.Type == "string" } // 32 bytes = 64 hex chars
	isDefault := func(value string) any {
		return mock.MatchedBy(func(dto *Model) bool { return dto.Value == value && dto.Type == "string" })
	}
	stored := func(key, value string) *Model { return &Model{Key: key, Value: value, Type: "string"} }
	tests := []struct {
		name          string
		mockSetup     func(*MockRepository)
		expectedError error
	}{
		{
			name: "successful initialization - all settings missing",
			mockSetup: func(repo *MockRepository) {
				repo.On("CreateIfAbsent", mock.Anything, "ACCESS_TOKEN_EXPIRED_IN", isDefault("15m")).Return(stored("ACCESS_TOKEN_EXPIRED_IN", "15m"), nil)
				repo.On("CreateIfAbsent", mock.Anything, "REFRESH_TOKEN_EXPIRED_IN", isDefault("720h")).Return(stored("REFRESH_TOKEN_EXPIRED_IN", "720h"), nil)
				repo.On("CreateIfAbsent", mock.Anything, shared.AccessTokenSecretKey, mock.MatchedBy(isSecret)).Return(stored(shared.AccessTokenSecretKey, "test_secret"), nil)
				repo.On("CreateIfAbsent", mock.Anything, shared.RefreshTokenSecretKey, mock.MatchedBy(isSecret)).Return(stored(shared.RefreshTokenSecretKey, "test_secret"), nil)
			},
		},
		{
			name: "successful initialization - some settings exist",
			mockSetup: func(repo *MockRepository) {
				repo.On("CreateIfAbsent", mock.Anything, "ACCESS_TOKEN_EXPIRED_IN", isDefault("15m")).Return(stored("ACCESS_TOKEN_EXPIRED_IN", "30m"), nil)
				repo.On("CreateIfAbsent", mock.Anything, "REFRESH_TOKEN_EXPIRED_IN", isDefault("720h")).Return(stored("REFRESH_TOKEN_EXPIRED_IN", "720h"), nil)
				// access token secret key - exists but empty
				repo.On("CreateIfAbsent", mock.Anything, shared.AccessTokenSecretKey, mock.MatchedBy(isSecret)).Return(stored(shared.AccessTokenSecretKey, ""), nil)
				repo.On("SetByKey", mock.Anything, shared.AccessTokenSecretKey, mock.MatchedBy(isSecret)).Return(stored(shared.AccessTokenSecretKey, "test_secret"), nil)
				repo.On("CreateIfAbsent", mock.Anything, shared.RefreshTokenSecretKey, mock.MatchedBy(isSecret)).Return(stored(shared.RefreshTokenSecretKey, "existing_secret"), nil)
			},
		},
		{
			name: "error creating access token expiration",
			mockSetup: func(repo *MockRepository) {
				repo.On("CreateIfAbsent", mock.Anything, "ACCESS_TOKEN_EXPIRED_IN", mock.Anything).Return(nil, errors.New("database error"))
			},
			expectedError: errors.New("failed to initialize access token expiration: database error"),
		},
		{
			name: "error creating refresh token expiration",
			mockSetup: func(repo *MockRepository) {
				repo.On("CreateIfAbsent", mock.Anything, "ACCESS_TOKEN_EXPIRED_IN", mock.Anything).Return(&Model{}, nil)
				repo.On("CreateIfAbsent", mock.Anything, "REFRESH_TOKEN_EXPIRED_IN", mock.Anything).Return(nil, errors.New("database error"))
			},
			expectedError: errors.New("failed to initialize refresh token expiration: database error"),
		},
		{
			name: "error creating access token secret key",
			mockSetup: func(repo *MockRepository) {
				repo.On("CreateIfAbsent", mock.Anything, "ACCESS_TOKEN_EXPIRED_IN", mock.Anything).Return(&Model{}, nil)
				repo.On("CreateIfAbsent", mock.Anything, "REFRESH_TOKEN_EXPIRED_IN", mock.Anything).Return(&Model{}, nil)
				repo.On("CreateIfAbsent", mock.Anything, shared.AccessTokenSecretKey, mock.Anything).Return(nil, errors.New("database error"))
			},
			expectedError: errors.New("failed to initialize access token secret key: database error"),
		},
		{
			name: "error creating refresh token secret key",
			mockSetup: func(repo *MockRepository) {
				repo.On("CreateIfAbsent", mock.Anything, "ACCESS_TOKEN_EXPIRED_IN", mock.Anything).Return(&Model{}, nil)
				repo.On("CreateIfAbsent", mock.Anything, "REFRESH_TOKEN_EXPIRED_IN", mock.Anything).Return(&Model{}, nil)
				repo.On("CreateIfAbsent", mock.Anything, shared.AccessTokenSecretKey, mock.Anything).Return(&Model{Value: "stored"}, nil)
				repo.On("CreateIfAbsent", mock.Anything, shared.RefreshTokenSecretKey, mock.Anything).Return(nil, errors.New("database error"))
			},
			expectedError: errors.New("failed to initialize refresh token secret key: database error"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockRepository{}
			logger := zap.NewNop().Sugar()
			service := NewService(mockRepo, logger)

			tt.mockSetup(mockRepo)

			err := service.InitializeSettings(context.Background())

			if tt.expectedError != nil {
				assert.Error(t, err)
				assert.Equal(t, tt.expectedError.Error(), err.Error())
			} else {
				assert.NoError(t, err)
			}

			mockRepo.AssertExpectations(t)
		})
	}
}

func TestServiceImpl_initializeDefaultSetting(t *testing.T) {
	tests := []struct {
		name          string
		mockSetup     func(*MockRepository)
		expectedError error
	}{
		{
			name: "asks for the default to be created if absent",
			mockSetup: func(repo *MockRepository) {
				repo.On("CreateIfAbsent", mock.Anything, "TEST_KEY", mock.MatchedBy(func(dto *Model) bool {
					return dto.Value == "default_value" && dto.Type == "string"
				})).Return(&Model{Key: "TEST_KEY", Value: "existing_value", Type: "string"}, nil)
			},
		},
		{
			name: "error creating the setting",
			mockSetup: func(repo *MockRepository) {
				repo.On("CreateIfAbsent", mock.Anything, "TEST_KEY", mock.Anything).Return(nil, errors.New("database error"))
			},
			expectedError: errors.New("database error"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockRepository{}
			service := NewService(mockRepo, zap.NewNop().Sugar())
			tt.mockSetup(mockRepo)

			// Cast to implementation to access private method
			err := service.(*ServiceImpl).initializeDefaultSetting(context.Background(), "TEST_KEY", "default_value", "string")

			if tt.expectedError != nil {
				assert.EqualError(t, err, tt.expectedError.Error())
			} else {
				assert.NoError(t, err)
			}
			mockRepo.AssertExpectations(t)
		})
	}
}

func TestServiceImpl_initializeSecretKey(t *testing.T) {
	isSecret := func(dto *Model) bool { return len(dto.Value) == 64 && dto.Type == "string" } // 32 bytes = 64 hex chars
	tests := []struct {
		name          string
		mockSetup     func(*MockRepository)
		expectedError error
	}{
		{
			name: "secret key stored - kept",
			mockSetup: func(repo *MockRepository) {
				repo.On("CreateIfAbsent", mock.Anything, "SECRET_KEY", mock.MatchedBy(isSecret)).Return(&Model{Key: "SECRET_KEY", Value: "existing_secret"}, nil)
			},
		},
		{
			name: "secret key stored but empty - replaced",
			mockSetup: func(repo *MockRepository) {
				repo.On("CreateIfAbsent", mock.Anything, "SECRET_KEY", mock.MatchedBy(isSecret)).Return(&Model{Key: "SECRET_KEY", Value: ""}, nil)
				repo.On("SetByKey", mock.Anything, "SECRET_KEY", mock.MatchedBy(isSecret)).Return(&Model{Key: "SECRET_KEY", Value: "generated_secret", Type: "string"}, nil)
			},
		},
		{
			name: "error creating secret key",
			mockSetup: func(repo *MockRepository) {
				repo.On("CreateIfAbsent", mock.Anything, "SECRET_KEY", mock.Anything).Return(nil, errors.New("database error"))
			},
			expectedError: errors.New("database error"),
		},
		{
			name: "error replacing empty secret key",
			mockSetup: func(repo *MockRepository) {
				repo.On("CreateIfAbsent", mock.Anything, "SECRET_KEY", mock.Anything).Return(&Model{Key: "SECRET_KEY", Value: ""}, nil)
				repo.On("SetByKey", mock.Anything, "SECRET_KEY", mock.Anything).Return(nil, errors.New("database error"))
			},
			expectedError: errors.New("database error"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRepo := &MockRepository{}
			service := NewService(mockRepo, zap.NewNop().Sugar())
			tt.mockSetup(mockRepo)

			// Cast to implementation to access private method
			err := service.(*ServiceImpl).initializeSecretKey(context.Background(), "SECRET_KEY")

			if tt.expectedError != nil {
				assert.EqualError(t, err, tt.expectedError.Error())
			} else {
				assert.NoError(t, err)
			}
			mockRepo.AssertExpectations(t)
		})
	}
}

func TestServiceImpl_generateSecretKey(t *testing.T) {
	service := &ServiceImpl{}

	// Test multiple generations to ensure randomness
	secret1, err1 := service.generateSecretKey()
	assert.NoError(t, err1)
	assert.Len(t, secret1, 64) // 32 bytes = 64 hex characters

	secret2, err2 := service.generateSecretKey()
	assert.NoError(t, err2)
	assert.Len(t, secret2, 64)

	// Ensure secrets are different (cryptographically random)
	assert.NotEqual(t, secret1, secret2)

	// Verify hex format
	for _, char := range secret1 {
		assert.Contains(t, "0123456789abcdef", string(char))
	}
}
