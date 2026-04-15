package secret

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"
)

// FileProvider implements both SecretProvider and SecretWriter for
// file-based secret storage with optional AES-256-GCM encryption.
type FileProvider struct {
	baseDir      string
	codec        codec
	resolver     nameResolver
	audit        AuditEmitter
	logger       *zap.Logger
	otel         *otelInstrumentation
	keyFilePath  string
	providerName string
	locks        sync.Map
}

// NewFileProvider creates a FileProvider configured via functional options.
func NewFileProvider(baseDir string, opts ...Option) (*FileProvider, error) {
	cfg := &providerConfig{
		logger: zap.NewNop(),
	}
	for _, opt := range opts {
		opt(cfg)
	}

	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBaseDirInaccessible, err)
	}

	info, err := os.Stat(absBase)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBaseDirInaccessible, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: path is not a directory", ErrBaseDirInaccessible)
	}

	if info.Mode().Perm()&0o004 != 0 {
		cfg.logger.Warn("secret.provider.init.perms",
			zap.String("base_dir", absBase),
			zap.String("permissions", fmt.Sprintf("%04o", info.Mode().Perm())),
		)
	}

	var c codec
	var keyPath string
	if cfg.encryptionKeyFile != "" {
		keyBytes, err := os.ReadFile(cfg.encryptionKeyFile)
		if err != nil {
			return nil, fmt.Errorf("%w: cannot read key file: %v", ErrKeyFileInvalid, err)
		}
		ec, err := newEncryptedCodec(keyBytes)
		for i := range keyBytes {
			keyBytes[i] = 0
		}
		if err != nil {
			return nil, err
		}
		c = ec
		keyPath = cfg.encryptionKeyFile
	} else {
		cfg.logger.Warn("secret.provider.init.no_encrypt",
			zap.String("base_dir", absBase),
		)
		c = &base64Codec{}
	}

	var resolver nameResolver
	if len(cfg.nameMappings) > 0 {
		r, err := newExplicitMapResolver(absBase, cfg.nameMappings)
		if err != nil {
			return nil, err
		}
		resolver = r
	} else {
		r, err := newConventionResolver(absBase)
		if err != nil {
			return nil, err
		}
		resolver = r
	}

	otelInstr := newOTelInstrumentation(cfg.meterProvider, cfg.tracerProvider)

	var auditor AuditEmitter
	switch {
	case cfg.auditEmitter != nil:
		auditor = cfg.auditEmitter
	case cfg.auditor != nil:
		auditor = newAuditAdapter(cfg.auditor, cfg.logger, "file", otelInstr.auditEmit)
	default:
		auditor = newNopAuditAdapter()
	}

	p := &FileProvider{
		baseDir:      absBase,
		codec:        c,
		resolver:     resolver,
		audit:        auditor,
		logger:       cfg.logger,
		otel:         otelInstr,
		keyFilePath:  keyPath,
		providerName: "file",
	}

	cfg.logger.Info("secret.provider.init",
		zap.String("base_dir", absBase),
		zap.String("codec", fmt.Sprintf("0x%02x", c.FormatVersion())),
		zap.String("resolver", fmt.Sprintf("%T", resolver)),
	)

	return p, nil
}

// Get retrieves a secret by logical name. It validates the name, resolves it
// to a filesystem path, reads the file, parses the format version, decodes via
// the appropriate codec, and returns the secret value.
func (p *FileProvider) Get(ctx context.Context, name string) (SecretValue, error) {
	start := time.Now()
	ctx, span := p.otel.startSpan(ctx, "secret.read",
		logicalNameAttr(name),
		providerAttr(p.providerName),
	)
	defer span.End()

	val, err := p.get(ctx, name)

	duration := time.Since(start).Seconds()
	p.otel.readDuration.Record(ctx, duration)

	result := "success"
	if err != nil {
		result = "error"
		if errors.Is(err, ErrNotFound) {
			result = "not_found"
		}
	}
	span.SetAttributes(attribute.String("result", result))
	p.otel.readTotal.Add(ctx, 1, metric.WithAttributes(resultAttr(result)))

	p.audit.Emit(ctx, AuditEvent{
		Action:     "secret.read",
		ActorID:    p.providerName,
		ActorType:  "system",
		TargetID:   name,
		TargetType: "secret",
		Result:     result,
		Metadata:   map[string]string{"provider": p.providerName},
	})

	return val, err
}

func (p *FileProvider) get(_ context.Context, name string) (SecretValue, error) {
	if err := ValidateName(name); err != nil {
		return SecretValue{}, err
	}

	absPath, err := p.resolver.Resolve(name)
	if err != nil {
		return SecretValue{}, err
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return SecretValue{}, fmt.Errorf("%w: %s", ErrNotFound, name)
		}
		return SecretValue{}, fmt.Errorf("failed to read secret file: %w", err)
	}

	version, payload, err := readFormatted(data)
	if err != nil {
		return SecretValue{}, err
	}

	if version != p.codec.FormatVersion() {
		p.logger.Debug("secret.read.format_mismatch",
			zap.String("name", name),
			zap.Uint8("file_version", version),
			zap.Uint8("codec_version", p.codec.FormatVersion()),
		)
	}

	var c codec
	switch version {
	case FormatVersionEncrypted:
		if ec, ok := p.codec.(*encryptedCodec); ok {
			c = ec
		} else {
			return SecretValue{}, fmt.Errorf("%w: file is encrypted but provider has no encryption key", ErrDecryptionFailed)
		}
	case FormatVersionBase64:
		c = &base64Codec{}
	default:
		return SecretValue{}, fmt.Errorf("%w: version byte 0x%02x", ErrUnsupportedFormat, version)
	}

	plaintext, err := c.Decode(payload)
	if err != nil {
		return SecretValue{}, err
	}

	p.logger.Debug("secret.read.success",
		zap.String("name", name),
		zap.Int("size", len(plaintext)),
	)

	return SecretValue{
		Data:     plaintext,
		Metadata: map[string]string{"provider": p.providerName},
	}, nil
}

// Put stores a secret under the given logical name. If a secret already
// exists, it is overwritten atomically via temp-file + rename.
// Concurrent writes to the same name are serialized by a per-name mutex.
func (p *FileProvider) Put(ctx context.Context, name string, value []byte) error {
	start := time.Now()
	ctx, span := p.otel.startSpan(ctx, "secret.write",
		logicalNameAttr(name),
		providerAttr(p.providerName),
	)
	defer span.End()

	err := p.put(ctx, name, value)

	duration := time.Since(start).Seconds()
	p.otel.writeDuration.Record(ctx, duration)

	result := "success"
	if err != nil {
		result = "error"
	}
	span.SetAttributes(attribute.String("result", result))
	p.otel.writeTotal.Add(ctx, 1, metric.WithAttributes(resultAttr(result)))

	p.audit.Emit(ctx, AuditEvent{
		Action:     "secret.write",
		ActorID:    p.providerName,
		ActorType:  "system",
		TargetID:   name,
		TargetType: "secret",
		Result:     result,
		Metadata:   map[string]string{"provider": p.providerName},
	})

	return err
}

func (p *FileProvider) put(_ context.Context, name string, value []byte) error {
	if err := ValidateName(name); err != nil {
		return err
	}

	absPath, err := p.resolver.Resolve(name)
	if err != nil {
		return err
	}

	mu := p.nameMutex(name)
	mu.Lock()
	defer func() {
		mu.Unlock()
		p.locks.Delete(name)
	}()

	encoded, err := p.codec.Encode(value)
	if err != nil {
		return fmt.Errorf("failed to encode secret: %w", err)
	}
	formatted := writeFormatted(p.codec.FormatVersion(), encoded)

	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	tmpFile, err := os.CreateTemp(dir, ".secret-*")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()

	if _, err := tmpFile.Write(formatted); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to write temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	if err := os.Chmod(tmpPath, 0o600); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to set file permissions: %w", err)
	}

	if err := os.Rename(tmpPath, absPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	p.logger.Info("secret.write.success",
		zap.String("name", name),
		zap.Int("size", len(value)),
	)

	return nil
}

// Delete removes the secret for the given logical name.
// Returns ErrNotFound if the secret does not exist.
func (p *FileProvider) Delete(ctx context.Context, name string) error {
	ctx, span := p.otel.startSpan(ctx, "secret.delete",
		logicalNameAttr(name),
		providerAttr(p.providerName),
	)
	defer span.End()

	err := p.delete(ctx, name)

	result := "success"
	if err != nil {
		result = "error"
		if errors.Is(err, ErrNotFound) {
			result = "not_found"
		}
	}
	span.SetAttributes(attribute.String("result", result))
	p.otel.deleteTotal.Add(ctx, 1, metric.WithAttributes(resultAttr(result)))

	p.audit.Emit(ctx, AuditEvent{
		Action:     "secret.delete",
		ActorID:    p.providerName,
		ActorType:  "system",
		TargetID:   name,
		TargetType: "secret",
		Result:     result,
		Metadata:   map[string]string{"provider": p.providerName},
	})

	return err
}

func (p *FileProvider) delete(_ context.Context, name string) error {
	if err := ValidateName(name); err != nil {
		return err
	}

	absPath, err := p.resolver.Resolve(name)
	if err != nil {
		return err
	}

	mu := p.nameMutex(name)
	mu.Lock()
	defer func() {
		mu.Unlock()
		p.locks.Delete(name)
	}()

	if _, err := os.Stat(absPath); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: %s", ErrNotFound, name)
		}
		return fmt.Errorf("failed to stat secret file: %w", err)
	}

	if err := os.Remove(absPath); err != nil {
		return fmt.Errorf("failed to remove secret file: %w", err)
	}

	p.logger.Info("secret.delete.success",
		zap.String("name", name),
	)

	return nil
}

// nameMutex returns a per-name mutex for serializing writes to the same secret.
func (p *FileProvider) nameMutex(name string) *sync.Mutex {
	val, _ := p.locks.LoadOrStore(name, &sync.Mutex{})
	return val.(*sync.Mutex)
}

// Health reports the operational status of the provider by checking that the
// base directory is accessible via os.Open (which requires read+execute, unlike
// os.Stat which only needs execute on the parent) and, if encryption is
// configured, that the key file is stat-able.
func (p *FileProvider) Health() HealthStatus {
	status := p.health()
	result := "healthy"
	if !status.Healthy {
		result = "unhealthy"
	}
	p.otel.healthCheck.Add(context.Background(), 1, metric.WithAttributes(resultAttr(result)))
	return status
}

func (p *FileProvider) health() HealthStatus {
	dir, err := os.Open(p.baseDir)
	if err != nil {
		return HealthStatus{
			Healthy: false,
			Reason:  fmt.Sprintf("base directory inaccessible: %v", err),
		}
	}
	_ = dir.Close()

	if p.keyFilePath != "" {
		if _, err := os.Stat(p.keyFilePath); err != nil {
			return HealthStatus{
				Healthy: false,
				Reason:  fmt.Sprintf("encryption key file inaccessible: %v", err),
			}
		}
	}

	return HealthStatus{Healthy: true}
}

// Name returns the provider identifier.
func (p *FileProvider) Name() string {
	return p.providerName
}
