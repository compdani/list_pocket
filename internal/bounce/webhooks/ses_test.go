package webhooks

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/compdani/list_pocket/models"
)

const testTopicARN = "arn:aws:sns:us-east-1:123456789012:test-topic"

// signSNSEnvelope installs a self-signed SNS cert in s's cache, signs n with
// the algorithm its SignatureVersion names, and returns the JSON envelope.
func signSNSEnvelope(t *testing.T, s *SES, n sesNotif) []byte {
	t.Helper()

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	certTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName: "ses-test",
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, certTemplate, certTemplate, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		t.Fatalf("parse cert: %v", err)
	}

	n.SigningCertURL = "https://sns.us-east-1.amazonaws.com/SimpleNotificationService-abcd1234.pem"
	s.certs["/SimpleNotificationService-abcd1234.pem"] = cert

	var signature []byte
	switch n.SignatureVersion {
	case "2":
		digest := sha256.Sum256(s.buildSignature(n))
		signature, err = rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	default:
		digest := sha1.Sum(s.buildSignature(n))
		signature, err = rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA1, digest[:])
	}
	if err != nil {
		t.Fatalf("sign notification: %v", err)
	}
	n.Signature = base64.StdEncoding.EncodeToString(signature)

	body, err := json.Marshal(n)
	if err != nil {
		t.Fatalf("marshal notification envelope: %v", err)
	}
	return body
}

func makeSignedSESNotification(t *testing.T, s *SES, notifType string, mailHeaders []map[string]string, headersTruncated bool) []byte {
	t.Helper()
	return makeSESMail(t, s, testTopicARN, "1", map[string]any{
		"eventType":        notifType,
		"notificationType": notifType,
	}, mailHeaders, headersTruncated)
}

// makeSESMail builds and signs an SES bounce/complaint notification. typeFields
// sets eventType and/or notificationType.
func makeSESMail(t *testing.T, s *SES, topic, sigVersion string, typeFields map[string]any, mailHeaders []map[string]string, headersTruncated bool) []byte {
	t.Helper()

	mailPayload := map[string]any{
		"bounce": map[string]any{
			"bounceType": "Permanent",
			"bouncedRecipients": []map[string]any{
				{"status": "5.1.1"},
			},
		},
		"mail": map[string]any{
			"timestamp":        "2026-04-22T10:15:30.123456789Z",
			"headersTruncated": headersTruncated,
			"destination":      []string{"User@Example.com"},
			"headers":          mailHeaders,
		},
	}

	for k, v := range typeFields {
		mailPayload[k] = v
	}

	mailJSON, err := json.Marshal(mailPayload)
	if err != nil {
		t.Fatalf("marshal mail payload: %v", err)
	}

	return signSNSEnvelope(t, s, sesNotif{
		Message:          string(mailJSON),
		MessageId:        "sns-message-id-1",
		Timestamp:        "2026-04-22T10:15:31.000Z",
		TopicArn:         topic,
		Type:             "Notification",
		SignatureVersion: sigVersion,
	})
}

func TestSESProcessBounceMixedIdentifierPayloads(t *testing.T) {
	tests := []struct {
		name            string
		headers         []map[string]string
		headersCut      bool
		expectCampaign  string
		expectMessageID string
	}{
		{
			name: "campaign record id with message id",
			headers: []map[string]string{
				{"name": models.EmailHeaderCampaignUUID, "value": "camprecid01234567"},
				{"name": models.EmailHeaderMessageId, "value": "<camprecid01234567@listpocket.local>"},
			},
			expectCampaign:  "camprecid01234567",
			expectMessageID: "camprecid01234567@listpocket.local",
		},
		{
			name: "campaign uuid with message id",
			headers: []map[string]string{
				{"name": models.EmailHeaderCampaignUUID, "value": "550e8400-e29b-41d4-a716-446655440000"},
				{"name": "message-id", "value": "<550e8400-e29b-41d4-a716-446655440000@listpocket.local>"},
			},
			expectCampaign:  "550e8400-e29b-41d4-a716-446655440000",
			expectMessageID: "550e8400-e29b-41d4-a716-446655440000@listpocket.local",
		},
		{
			name: "campaign record id without message id",
			headers: []map[string]string{
				{"name": models.EmailHeaderCampaignUUID, "value": "camprecid98765432"},
			},
			expectCampaign:  "camprecid98765432",
			expectMessageID: "",
		},
		{
			name: "campaign uuid without message id",
			headers: []map[string]string{
				{"name": models.EmailHeaderCampaignUUID, "value": "f47ac10b-58cc-4372-a567-0e02b2c3d479"},
			},
			expectCampaign:  "f47ac10b-58cc-4372-a567-0e02b2c3d479",
			expectMessageID: "",
		},
		{
			name: "headers truncated drops campaign and message ids",
			headers: []map[string]string{
				{"name": models.EmailHeaderCampaignUUID, "value": "camprecid01234567"},
				{"name": models.EmailHeaderMessageId, "value": "<camprecid01234567@listpocket.local>"},
			},
			headersCut:      true,
			expectCampaign:  "",
			expectMessageID: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewSES([]string{testTopicARN})
			payload := makeSignedSESNotification(t, s, "Bounce", tt.headers, tt.headersCut)

			out, err := s.ProcessBounce(payload)
			if err != nil {
				t.Fatalf("ProcessBounce returned error: %v", err)
			}
			if out.Source != "ses" {
				t.Fatalf("source=%q, want ses", out.Source)
			}
			if out.Type != models.BounceTypeHard {
				t.Fatalf("type=%q, want %q", out.Type, models.BounceTypeHard)
			}
			if out.Email != "user@example.com" {
				t.Fatalf("email=%q, want user@example.com", out.Email)
			}
			if out.CampaignUUID != tt.expectCampaign {
				t.Fatalf("campaign=%q, want %q", out.CampaignUUID, tt.expectCampaign)
			}
			if out.MessageID != tt.expectMessageID {
				t.Fatalf("message_id=%q, want %q", out.MessageID, tt.expectMessageID)
			}
		})
	}
}

func TestSESTopicAllowlist(t *testing.T) {
	typ := map[string]any{"notificationType": "Bounce"}

	t.Run("allowed topic", func(t *testing.T) {
		s := NewSES([]string{" " + testTopicARN + " "})
		if _, err := s.ProcessBounce(makeSESMail(t, s, testTopicARN, "1", typ, nil, false)); err != nil {
			t.Fatalf("ProcessBounce: %v", err)
		}
	})

	t.Run("other topic is rejected even with a valid signature", func(t *testing.T) {
		s := NewSES([]string{testTopicARN})
		payload := makeSESMail(t, s, "arn:aws:sns:us-east-1:999999999999:attacker", "1", typ, nil, false)
		if _, err := s.ProcessBounce(payload); !errors.Is(err, ErrTopicNotAllowed) {
			t.Fatalf("ProcessBounce err=%v, want ErrTopicNotAllowed", err)
		}
		if err := s.VerifyNotification(payload); !errors.Is(err, ErrTopicNotAllowed) {
			t.Fatalf("VerifyNotification err=%v, want ErrTopicNotAllowed", err)
		}
		if err := s.ProcessSubscription(payload); !errors.Is(err, ErrTopicNotAllowed) {
			t.Fatalf("ProcessSubscription err=%v, want ErrTopicNotAllowed", err)
		}
	})

	t.Run("empty allowlist rejects everything", func(t *testing.T) {
		s := NewSES(nil)
		if s.HasAllowedTopics() {
			t.Fatal("HasAllowedTopics() = true for empty list")
		}
		payload := makeSESMail(t, s, testTopicARN, "1", typ, nil, false)
		if _, err := s.ProcessBounce(payload); !errors.Is(err, ErrTopicNotAllowed) {
			t.Fatalf("ProcessBounce err=%v, want ErrTopicNotAllowed", err)
		}
	})
}

func TestSESSignatureVersions(t *testing.T) {
	typ := map[string]any{"notificationType": "Bounce"}
	s := NewSES([]string{testTopicARN})

	if err := s.VerifyNotification(makeSESMail(t, s, testTopicARN, "2", typ, nil, false)); err != nil {
		t.Fatalf("SignatureVersion 2: %v", err)
	}

	payload := makeSESMail(t, s, testTopicARN, "1", typ, nil, false)
	var n sesNotif
	_ = json.Unmarshal(payload, &n)
	n.Message = `{"notificationType":"Bounce","mail":{"destination":["victim@example.com"]}}`
	tampered, _ := json.Marshal(n)
	if err := s.VerifyNotification(tampered); err == nil {
		t.Fatal("tampered message verified")
	}

	n.SignatureVersion = "3"
	unknown, _ := json.Marshal(n)
	if err := s.VerifyNotification(unknown); err == nil {
		t.Fatal("unknown signature version verified")
	}
}

func TestSESConfigurationSetComplaint(t *testing.T) {
	s := NewSES([]string{testTopicARN})
	// Configuration-set event publishing sets only eventType.
	payload := makeSESMail(t, s, testTopicARN, "1", map[string]any{"eventType": "Complaint"}, nil, false)
	out, err := s.ProcessBounce(payload)
	if err != nil {
		t.Fatalf("ProcessBounce: %v", err)
	}
	if out.Type != models.BounceTypeComplaint {
		t.Fatalf("type=%q, want complaint", out.Type)
	}
}

func TestSESUnsubscribeConfirmationIsNotFollowed(t *testing.T) {
	s := NewSES([]string{testTopicARN})
	// SubscribeURL points nowhere reachable; following it would fail the call.
	payload := signSNSEnvelope(t, s, sesNotif{
		Message:          "You have chosen to deactivate subscription",
		MessageId:        "sns-message-id-2",
		Timestamp:        "2026-04-22T10:15:31.000Z",
		TopicArn:         testTopicARN,
		Type:             "UnsubscribeConfirmation",
		SignatureVersion: "1",
		Token:            "tok",
		SubscribeURL:     "https://sns.us-east-1.amazonaws.com.invalid/?Action=ConfirmSubscription",
	})
	if err := s.ProcessSubscription(payload); err != nil {
		t.Fatalf("ProcessSubscription: %v", err)
	}
}
