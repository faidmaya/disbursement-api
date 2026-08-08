package service

import (
	"errors"
	"time"

	"disbursement-platform/internal/dto"
	"disbursement-platform/internal/logger"
	"disbursement-platform/internal/model"
	"disbursement-platform/internal/repository"
	"disbursement-platform/internal/config"
	"disbursement-platform/internal/utils"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type AuthService struct {
	userRepo        *repository.UserRepository
	refreshRepo     *repository.RefreshTokenRepository
	cfg             *config.Config
}

func NewAuthService(
	userRepo *repository.UserRepository,
	refreshRepo *repository.RefreshTokenRepository,
	cfg *config.Config,
) *AuthService {

	return &AuthService{
		userRepo:    userRepo,
		refreshRepo: refreshRepo,
		cfg:         cfg,
	}
}
func (s *AuthService) Register(
	req dto.RegisterRequest,
) error {

	_, err := s.userRepo.FindByUsername(req.Username)

	if err == nil {
		return errors.New("username already exists")
	}

	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	hashedPassword, err := bcrypt.GenerateFromPassword(
		[]byte(req.Password),
		bcrypt.DefaultCost,
	)

	if err != nil {
		return err
	}

	user := model.User{
		Username: req.Username,
		Password: string(hashedPassword),
		Role:     req.Role,
	}

	return s.userRepo.Create(&user)
}

func (s *AuthService) Login(
	req dto.LoginRequest,
) (*dto.LoginResponse, error) {

	user, err := s.userRepo.FindByUsername(req.Username)
	if err != nil {
		return nil, errors.New("invalid username or password")
	}

	err = bcrypt.CompareHashAndPassword(
		[]byte(user.Password),
		[]byte(req.Password),
	)

	if err != nil {
		return nil, errors.New("invalid username or password")
	}

	token, err := utils.GenerateJWT(
		user.Username,
		user.Role,
		s.cfg.JWTSecret,
	)

	if err != nil {
		return nil, err
	}

	// create refresh token (raw)
	rt := utils.GenerateRandomToken()
	hash := utils.HashString(rt)
	expires := time.Now().Add(7 * 24 * time.Hour)

	record := model.RefreshToken{
		TokenHash: hash,
		UserID:    user.ID,
		ExpiresAt: expires,
	}

	if err := s.refreshRepo.Create(&record); err != nil {
		// if refresh token cannot be stored, still return access token
		// but log server-side (avoid failing login)
		logger.Error("refresh_token_persist_failed", map[string]interface{}{"error": err.Error(), "user": user.Username})
	}

	return &dto.LoginResponse{
		Token:        token,
		RefreshToken: rt,
	}, nil
}

func (s *AuthService) Refresh(refreshToken string) (*dto.LoginResponse, error) {
	if refreshToken == "" {
		return nil, errors.New("refresh token required")
	}
	hash := utils.HashString(refreshToken)
	rec, err := s.refreshRepo.FindByHash(hash)
	if err != nil {
		return nil, errors.New("invalid refresh token")
	}
	if rec.Revoked || rec.ExpiresAt.Before(time.Now()) {
		return nil, errors.New("refresh token invalid or expired")
	}
	// fetch user
	user, err := s.userRepo.FindByID(rec.UserID)
	if err != nil {
		return nil, errors.New("user not found")
	}
	// generate new access token
	token, err := utils.GenerateJWT(user.Username, user.Role, s.cfg.JWTSecret)
	if err != nil {
		return nil, err
	}
	return &dto.LoginResponse{Token: token}, nil
}

func (s *AuthService) Logout(refreshToken string) error {
	if refreshToken == "" {
		return errors.New("refresh token required")
	}
	hash := utils.HashString(refreshToken)
	return s.refreshRepo.RevokeByHash(hash)
}