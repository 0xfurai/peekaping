package certificate

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"peekaping/internal/modules/events"
	"peekaping/internal/modules/monitor_tls_info"
	"peekaping/internal/modules/notification_sent_history"
	"peekaping/internal/modules/shared"
	"peekaping/internal/modules/workspace"
	"slices"
	"strings"
	"time"

	"go.uber.org/zap"
)

type Service interface {
	// CheckCertificateExpiry sends the notifications for the certificate of a monitor of the
	// workspace that are due at the days the workspace asks for
	CheckCertificateExpiry(ctx context.Context, workspaceID workspace.ID, tlsInfo *TLSInfo, monitorID string, monitorName string) error
	UpdateTLSInfo(ctx context.Context, monitorID string, tlsInfo *TLSInfo) error
	// GetNotificationDays returns the certificate expiry notification days of the workspace
	GetNotificationDays(ctx context.Context, workspaceID workspace.ID) ([]int, error)
	SetNotificationDays(ctx context.Context, workspaceID workspace.ID, days []int) error
}

type ServiceImpl struct {
	settingService             shared.WorkspaceSettingService
	notificationService        NotificationService
	notificationHistoryService notification_sent_history.Service
	tlsInfoService             monitor_tls_info.Service
	logger                     *zap.SugaredLogger
}

// NotificationService interface for sending certificate expiry notifications
type NotificationService interface {
	SendCertificateExpiryNotification(ctx context.Context, monitorID string, monitorName string, certInfo *CertificateInfo, daysRemaining int, targetDays int) error
}

func NewService(
	settingService shared.WorkspaceSettingService,
	notificationService NotificationService,
	notificationHistoryService notification_sent_history.Service,
	tlsInfoService monitor_tls_info.Service,
	logger *zap.SugaredLogger,
) Service {
	return &ServiceImpl{
		settingService:             settingService,
		notificationService:        notificationService,
		notificationHistoryService: notificationHistoryService,
		tlsInfoService:             tlsInfoService,
		logger:                     logger.Named("[certificate-service]"),
	}
}

// CheckCertificateExpiry checks certificate expiry and sends notifications if needed
func (s *ServiceImpl) CheckCertificateExpiry(ctx context.Context, workspaceID workspace.ID, tlsInfo *TLSInfo, monitorID string, monitorName string) error {
	if tlsInfo == nil || tlsInfo.CertInfo == nil {
		s.logger.Debug("No TLS info or certificate info available")
		return nil
	}

	// The days are those of the monitor's workspace
	notifyDays, err := s.GetNotificationDays(ctx, workspaceID)
	if err != nil {
		s.logger.Errorf("Failed to get notification days: %v", err)
		return err
	}

	if len(notifyDays) == 0 {
		s.logger.Debug("No notification days configured, skipping certificate expiry check")
		return nil
	}

	// Walk through the certificate chain
	certInfo := tlsInfo.CertInfo
	for certInfo != nil {
		if err := s.checkSingleCertificate(ctx, certInfo, monitorID, monitorName, notifyDays); err != nil {
			s.logger.Errorf("Failed to check certificate %s: %v", certInfo.Subject, err)
		}
		certInfo = certInfo.IssuerCertificate
	}

	return nil
}

// checkSingleCertificate checks a single certificate for expiry with notification deduplication
func (s *ServiceImpl) checkSingleCertificate(ctx context.Context, certInfo *CertificateInfo, monitorID string, monitorName string, notifyDays []int) error {
	// Skip root certificates as they're typically managed by the system
	if IsRootCertificate(certInfo.Fingerprint256) {
		s.logger.Debugf("Skipping root certificate: %s", certInfo.Subject)
		return nil
	}

	subjectCN := extractCommonName(certInfo.Subject)

	if certificateExpired(certInfo) {
		return nil
	}

	// Only the nearest threshold the certificate is inside matters. A sent
	// threshold also covers the farther ones, so a certificate first seen
	// inside several thresholds gets one certificate expiry notification, for
	// the nearest. If that notification fails, the next check retries it.
	for _, targetDays := range slices.Sorted(slices.Values(notifyDays)) {
		if certInfo.DaysRemaining > targetDays {
			continue
		}

		s.notifyThreshold(ctx, certInfo, subjectCN, monitorID, monitorName, targetDays)
		return nil
	}

	return nil
}

// certificateExpired is whether the certificate has expired already
func certificateExpired(certInfo *CertificateInfo) bool {
	// Days remaining are truncated toward zero, so a certificate that expired
	// less than a day ago still has 0. ValidTo catches it when it's known.
	return certInfo.DaysRemaining < 0 || (!certInfo.ValidTo.IsZero() && !certInfo.ValidTo.After(time.Now()))
}

// notifyThreshold sends the notification for the threshold unless it was sent for this one or a
// nearer one, and records that it was sent. A failure is logged and goes no further.
func (s *ServiceImpl) notifyThreshold(ctx context.Context, certInfo *CertificateInfo, subjectCN, monitorID, monitorName string, targetDays int) {
	// Check if we already sent a notification for this threshold or a nearer one
	alreadySent, err := s.notificationHistoryService.CheckIfNotificationSent(ctx, notification_sent_history.TypeCertificate, monitorID, targetDays)
	if err != nil {
		s.logger.Errorf("Failed to check notification history: %v", err)
		return
	}

	if alreadySent {
		s.logger.Debugf("Certificate notification already sent for monitor %s, threshold %d days", monitorID, targetDays)
		return
	}

	s.logger.Infof("Sending certificate expiry notification: %s expires in %d days (threshold: %d)", subjectCN, certInfo.DaysRemaining, targetDays)

	// Send notification
	if err := s.notificationService.SendCertificateExpiryNotification(
		ctx, monitorID, monitorName, certInfo, certInfo.DaysRemaining, targetDays,
	); err != nil {
		s.logger.Errorf("Failed to send certificate expiry notification: %v", err)
		return
	}

	// Record that we sent the notification
	if err := s.notificationHistoryService.RecordNotificationSent(ctx, notification_sent_history.TypeCertificate, monitorID, targetDays); err != nil {
		s.logger.Errorf("Failed to record notification sent: %v", err)
	}
}

// UpdateTLSInfo updates TLS info and handles certificate changes (clears notification history if cert changed)
func (s *ServiceImpl) UpdateTLSInfo(ctx context.Context, monitorID string, tlsInfo *TLSInfo) error {
	changed, err := s.certificateChanged(ctx, monitorID, tlsInfo)
	if err != nil {
		s.logger.Errorf("Failed to get previous TLS info: %v", err)
		// Continue anyway, just don't clear history
	}

	if changed {
		s.logger.Infof("Certificate changed for monitor %s, clearing notification history", monitorID)
		// Clear notification history for certificate type
		if err := s.notificationHistoryService.ClearNotificationHistory(ctx, monitorID, notification_sent_history.TypeCertificate); err != nil {
			s.logger.Errorf("Failed to clear notification history: %v", err)
		}
	}

	// Store the new TLS info
	return s.storeTLSInfo(ctx, monitorID, tlsInfo)
}

// certificateChanged is whether the certificate in tlsInfo is not the one the monitor's notification
// history is about: its fingerprint differs from the stored one, or none is stored. None stored
// means the monitor's first check, or that the stored TLS info was deleted after the TLS info
// retention (a paused monitor) and the certificate may have been renewed since. Records left from
// before are of no use then, and would keep the new certificate's notifications from being sent.
func (s *ServiceImpl) certificateChanged(ctx context.Context, monitorID string, tlsInfo *TLSInfo) (bool, error) {
	if tlsInfo == nil || tlsInfo.CertInfo == nil {
		return false, nil
	}
	previous, err := s.tlsInfoService.GetTLSInfo(ctx, monitorID)
	if err != nil {
		return false, fmt.Errorf("failed to get TLS info: %w", err)
	}
	if previous == nil {
		return true, nil
	}
	// TLS info stored for a failed check holds no certificate: nothing to compare with
	if previous.CertInfo == nil {
		return false, nil
	}
	return previous.CertInfo.Fingerprint256 != tlsInfo.CertInfo.Fingerprint256, nil
}

// storeTLSInfo stores TLS info for a monitor
func (s *ServiceImpl) storeTLSInfo(ctx context.Context, monitorID string, tlsInfo *TLSInfo) error {
	err := s.tlsInfoService.StoreTLSInfoObject(ctx, monitorID, tlsInfo)
	if err != nil {
		return fmt.Errorf("failed to store TLS info: %w", err)
	}

	return nil
}

// GetNotificationDays retrieves the certificate expiry notification days from the workspace's settings
func (s *ServiceImpl) GetNotificationDays(ctx context.Context, workspaceID workspace.ID) ([]int, error) {
	const settingKey = workspace.CertExpiryNotifyDaysKey

	setting, err := s.settingService.GetByKey(ctx, workspaceID, settingKey)
	if err != nil {
		return nil, fmt.Errorf("failed to get certificate notification days setting: %w", err)
	}

	// A workspace that has none stored uses the defaults. They are not stored here: the check
	// reads this on every result.
	if setting == nil {
		return []int{7, 14, 21}, nil
	}

	// Parse the JSON array from the setting value
	var days []int
	if err := json.Unmarshal([]byte(setting.Value), &days); err != nil {
		s.logger.Errorf("Failed to parse notification days from setting: %v", err)
		// Return default on parse error
		return []int{7, 14, 21}, nil
	}

	return days, nil
}

// SetNotificationDays sets the certificate expiry notification days in the workspace's settings
func (s *ServiceImpl) SetNotificationDays(ctx context.Context, workspaceID workspace.ID, days []int) error {
	const settingKey = workspace.CertExpiryNotifyDaysKey

	// Convert to JSON
	jsonData, err := json.Marshal(days)
	if err != nil {
		return fmt.Errorf("failed to marshal notification days: %w", err)
	}

	// Save to settings
	model := &shared.SettingModel{
		Value: string(jsonData),
		Type:  "json",
	}

	_, err = s.settingService.SetByKey(ctx, workspaceID, settingKey, model)
	if err != nil {
		return fmt.Errorf("failed to save notification days setting: %w", err)
	}

	s.logger.Infof("Updated certificate expiry notification days: %v", days)
	return nil
}

// ExtractCertificateFromTLSConn extracts certificate information from a TLS connection
func ExtractCertificateFromTLSConn(conn *tls.Conn) *TLSInfo {
	if conn == nil {
		return &TLSInfo{Valid: false}
	}

	state := conn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return &TLSInfo{Valid: false}
	}

	// Get the first certificate (server certificate)
	serverCert := state.PeerCertificates[0]

	// Check if the certificate chain is verified
	verified := len(state.VerifiedChains) > 0

	return shared.ParseCertificateChain(serverCert, verified)
}

// extractCommonName extracts the common name from a certificate subject string
func extractCommonName(subject string) string {
	// Simple extraction - in a real implementation you might want to use proper DN parsing
	if idx := strings.Index(subject, "CN="); idx != -1 {
		cn := subject[idx+3:]
		if idx := strings.Index(cn, ","); idx != -1 {
			cn = cn[:idx]
		}
		return cn
	}
	return subject
}

// Helper function to check if certificate expiry notification is enabled
func (s *ServiceImpl) IsExpiryNotificationEnabled(ctx context.Context, workspaceID workspace.ID) bool {
	days, err := s.GetNotificationDays(ctx, workspaceID)
	if err != nil {
		s.logger.Errorf("Failed to check if expiry notification is enabled: %v", err)
		return false
	}
	return len(days) > 0
}

// CertificateExpiry is published when a monitor's certificate is close to expiring
var CertificateExpiry = events.NewTopic("certificate.expiry", func(e CertificateExpiryEvent) string { return e.MonitorID })

// CertificateExpiryEvent represents a certificate expiry event payload
type CertificateExpiryEvent struct {
	MonitorID     string           `json:"monitor_id"`
	MonitorName   string           `json:"monitor_name"`
	CertInfo      *CertificateInfo `json:"cert_info"`
	DaysRemaining int              `json:"days_remaining"`
	TargetDays    int              `json:"target_days"`
	Message       string           `json:"message"`
}

// EventBasedNotificationService integrates with the existing notification system via events
type EventBasedNotificationService struct {
	eventBus events.EventBus
	logger   *zap.SugaredLogger
}

func NewEventBasedNotificationService(eventBus events.EventBus, logger *zap.SugaredLogger) NotificationService {
	return &EventBasedNotificationService{
		eventBus: eventBus,
		logger:   logger,
	}
}

func (s *EventBasedNotificationService) SendCertificateExpiryNotification(
	ctx context.Context,
	monitorID string,
	monitorName string,
	certInfo *CertificateInfo,
	daysRemaining int,
	targetDays int,
) error {
	subjectCN := extractCommonName(certInfo.Subject)
	message := fmt.Sprintf(
		"Certificate expiry warning: Certificate '%s' (%s) expires in %d days",
		subjectCN,
		certInfo.CertType,
		daysRemaining,
	)

	// Create certificate expiry event
	event := CertificateExpiryEvent{
		MonitorID:     monitorID,
		MonitorName:   monitorName,
		CertInfo:      certInfo,
		DaysRemaining: daysRemaining,
		TargetDays:    targetDays,
		Message:       message,
	}

	// A failed publish is returned, so the caller doesn't record the notification as sent and
	// the next check tries again.
	if err := events.Publish(ctx, s.eventBus, CertificateExpiry, event); err != nil {
		return fmt.Errorf("failed to publish certificate expiry event: %w", err)
	}

	s.logger.Infof("Published certificate expiry event for monitor %s: %s", monitorName, message)
	return nil
}

// SimpleNotificationService is a basic implementation of NotificationService for backward compatibility
type SimpleNotificationService struct {
	logger *zap.SugaredLogger
}

func (s *SimpleNotificationService) SendCertificateExpiryNotification(
	ctx context.Context,
	monitorID string,
	monitorName string,
	certInfo *CertificateInfo,
	daysRemaining int,
	targetDays int,
) error {
	subjectCN := extractCommonName(certInfo.Subject)
	message := fmt.Sprintf(
		"Certificate expiry warning for monitor '%s': Certificate '%s' (%s) expires in %d days (threshold: %d days)",
		monitorName,
		subjectCN,
		certInfo.CertType,
		daysRemaining,
		targetDays,
	)

	s.logger.Warnf("Certificate Expiry Notification: %s", message)
	return nil
}
