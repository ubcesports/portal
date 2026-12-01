package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ubcesports/memberships/internal/cache"
	"github.com/ubcesports/memberships/internal/database/db"
	"github.com/ubcesports/memberships/internal/dto"
	"github.com/ubcesports/memberships/internal/repository"
	"github.com/ubcesports/memberships/internal/util"
)

const (
	execProfilesCacheKey = "portal:exec_profiles:public"
	execProfilesCacheTTL = 15 * time.Minute
)

type ExecProfileService struct {
	execProfileRepository *repository.ExecProfileRepository
	execProfilesCache     cache.Cache
}

func NewExecProfileService(execProfileRepository *repository.ExecProfileRepository, execProfilesCache cache.Cache) *ExecProfileService {
	return &ExecProfileService{execProfileRepository: execProfileRepository, execProfilesCache: execProfilesCache}
}

func (s *ExecProfileService) GetExecProfiles(ctx context.Context) ([]*dto.ExecProfileDTO, error) {
	return cache.GetOrLoad(ctx, s.execProfilesCache, execProfilesCacheKey, execProfilesCacheTTL, s.loadExecProfiles)
}

func (s *ExecProfileService) loadExecProfiles(ctx context.Context) ([]*dto.ExecProfileDTO, error) {
	rows, err := s.execProfileRepository.GetExecProfiles(ctx)
	if err != nil {
		return nil, err
	}

	var execProfiles []*dto.ExecProfileDTO
	for _, row := range rows {
		execProfile, err := buildExecProfile(row)
		if err != nil {
			return nil, err
		}
		execProfiles = append(execProfiles, execProfile)
	}

	return execProfiles, nil
}

func (s *ExecProfileService) GetExecProfileByUserID(ctx context.Context, userId string) (*dto.ExecProfileDTO, error) {
	row, err := s.execProfileRepository.GetExecProfileByUserID(ctx, userId)
	if err != nil {
		return nil, fmt.Errorf("get exec profile: %w", err)
	}

	return buildExecProfileFields(row.FullName, row.AvatarUrl, row.Title, row.DisplayGroup, row.SocialLinks)
}

func (s *ExecProfileService) UpdateExecSocialLink(ctx context.Context, userId string, platform db.ExecSocialPlatformType, url string) error {
	if err := s.execProfileRepository.UpdateExecSocialLink(ctx, userId, platform, url); err != nil {
		return fmt.Errorf("update exec social link: %w", err)
	}
	invalidateExecProfilesCache(ctx, s.execProfilesCache)
	return nil
}

func (s *ExecProfileService) DeleteExecSocialLink(ctx context.Context, userId string, platform db.ExecSocialPlatformType) error {
	if err := s.execProfileRepository.DeleteExecSocialLink(ctx, userId, platform); err != nil {
		return fmt.Errorf("delete exec social link: %w", err)
	}
	invalidateExecProfilesCache(ctx, s.execProfilesCache)
	return nil
}

func (s *ExecProfileService) UpdateExecProfileTitle(ctx context.Context, userId string, title string) (db.GetExecProfileByUserIDRow, error) {
	updated, err := s.execProfileRepository.UpdateExecProfileByUserID(ctx, userId, title, 0, "")
	if err != nil {
		return db.GetExecProfileByUserIDRow{}, fmt.Errorf("update exec profile title: %w", err)
	}
	invalidateExecProfilesCache(ctx, s.execProfilesCache)
	return updated, nil
}

/*
	Private functions
*/

// invalidateExecProfilesCache runs after a committed write. A failed delete is logged
// rather than returned, because the write already succeeded and the entry expires after its TTL.
func invalidateExecProfilesCache(ctx context.Context, c cache.Cache) {
	if c == nil {
		return
	}
	if err := c.Delete(ctx, execProfilesCacheKey); err != nil {
		slog.WarnContext(ctx, "unable to invalidate exec profiles cache", "error", err)
	}
}

func buildExecProfile(row db.GetExecProfilesRow) (*dto.ExecProfileDTO, error) {
	return buildExecProfileFields(row.FullName, row.AvatarUrl, row.Title, row.DisplayGroup, row.SocialLinks)
}

func buildExecProfileFields(fullName string, avatarURL pgtype.Text, title string, displayGroup db.ExecDisplayGroupType, socialLinksValue interface{}) (*dto.ExecProfileDTO, error) {
	// Unmarshal the social links JSON into a slice of ExecProfileSocialLinkDTO
	socialLinksJSON, err := json.Marshal(socialLinksValue)
	if err != nil {
		return nil, fmt.Errorf("marshal social links: %w", err)
	}
	var socialLinks []dto.ExecProfileSocialLinkDTO
	if err := json.Unmarshal(socialLinksJSON, &socialLinks); err != nil {
		return nil, fmt.Errorf("unmarshal social links: %w", err)
	}

	// Build exec profile DTO
	execProfile := &dto.ExecProfileDTO{
		FullName:     fullName,
		AvatarURL:    util.TextPointer(avatarURL),
		Title:        title,
		DisplayGroup: dto.ExecDisplayGroupType(displayGroup),
		SocialLinks:  socialLinks,
	}

	return execProfile, nil
}
