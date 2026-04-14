package secret

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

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
	if cfg.nameMappings != nil && len(cfg.nameMappings) > 0 {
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

	var auditor AuditEmitter
	if cfg.auditEmitter != nil {
		auditor = cfg.auditEmitter
	} else {
		auditor = newNopAuditAdapter()
	}

	otelInstr := newOTelInstrumentation(cfg.meterProvider, cfg.tracerProvider)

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

// Name returns the provider identifier.
func (p *FileProvider) Name() string {
	return p.providerName
}
