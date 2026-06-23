package sessions

import (
	// T002: confirm registry client pattern is importable from this slice.
	_ "github.com/bivas/agentkeeper/internal/session/registry"
	// T002: confirm pkg/audit is importable from this slice.
	_ "github.com/bivas/agentkeeper/pkg/audit"
	// T002: confirm pkg/httpmw is importable from this slice.
	_ "github.com/bivas/agentkeeper/pkg/httpmw"
	// T002: confirm pkg/operator is importable from this slice.
	_ "github.com/bivas/agentkeeper/pkg/operator"
)
