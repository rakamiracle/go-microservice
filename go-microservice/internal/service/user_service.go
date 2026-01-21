package service

import (
	"errors"
	"time"

	"github.com/username/go-microservice/config"
	"github.com/username/go-microservice/internal/model"
	"github.com/username/go-microservice/internal/repository"
	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

type UserService interface {
	Register(user *model.User) error
	Login(email, password string) (string, error)
	GetProfile(uuid string) (*model.User, error)
	UpdateProfile(uuid string, updateData map[string]interface{}) error
	ListUsers(page, limit int) ([]model.User, int64, error)
	DeleteUser(uuid string) error
}

type userService struct {
	userRepo repository.UserRepository
	logger   *zap.Logger
	cfg      *config.Config
}

func NewUserService(userRepo repository.UserRepository, cfg *config.Config) UserService {
	return &userService{
		userRepo: userRepo,
		logger:   zap.L(),
		cfg:      cfg,
	}
}

func (s *userService) Register(user *model.User) error {
	// Check if user exists
	existingUser, err := s.userRepo.FindByEmail(user.Email)
	if err == nil && existingUser != nil {
		return errors.New("email already registered")
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		s.logger.Error("Failed to hash password", zap.Error(err))
		return errors.New("failed to process password")
	}
	user.Password = string(hashedPassword)

	// Set default values
	user.Status = "active"
	user.Role = "user"

	return s.userRepo.Create(user)
}

func (s *userService) Login(email, password string) (string, error) {
	user, err := s.userRepo.FindByEmail(email)
	if err != nil {
		return "", errors.New("invalid credentials")
	}

	// Check password
	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password))
	if err != nil {
		return "", errors.New("invalid credentials")
	}

	// Check if user is active
	if user.Status != "active" {
		return "", errors.New("account is not active")
	}

	// Generate JWT token
	token, err := s.generateJWTToken(user)
	if err != nil {
		s.logger.Error("Failed to generate token", zap.Error(err))
		return "", errors.New("failed to generate token")
	}

	return token, nil
}

func (s *userService) generateJWTToken(user *model.User) (string, error) {
	expiration, err := time.ParseDuration(s.cfg.JWT.Expiration)
	if err != nil {
		expiration = 24 * time.Hour
	}

	claims := jwt.MapClaims{
		"uuid":  user.UUID,
		"email": user.Email,
		"role":  user.Role,
		"exp":   time.Now().Add(expiration).Unix(),
		"iat":   time.Now().Unix(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.cfg.JWT.Secret))
}

func (s *userService) GetProfile(uuid string) (*model.User, error) {
	return s.userRepo.FindByUUID(uuid)
}

func (s *userService) UpdateProfile(uuid string, updateData map[string]interface{}) error {
	user, err := s.userRepo.FindByUUID(uuid)
	if err != nil {
		return errors.New("user not found")
	}

	// Remove fields that shouldn't be updated
	delete(updateData, "id")
	delete(updateData, "uuid")
	delete(updateData, "created_at")
	delete(updateData, "password") // Password update should use separate endpoint

	// Update fields
	if name, ok := updateData["name"].(string); ok && name != "" {
		user.Name = name
	}
	if email, ok := updateData["email"].(string); ok && email != "" {
		user.Email = email
	}

	return s.userRepo.Update(user)
}

func (s *userService) ListUsers(page, limit int) ([]model.User, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	offset := (page - 1) * limit

	return s.userRepo.List(offset, limit)
}

func (s *userService) DeleteUser(uuid string) error {
	return s.userRepo.Delete(uuid)
}