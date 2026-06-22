/* global React, Badge, Table, Th, Td */
const { useMemo } = React;

function formatScope(scope) {
  if (scope === "*") return "All environments";
  if (Array.isArray(scope)) return scope.join(", ");
  return String(scope);
}

function RolesPage({ goto }) {
  const D = window.AK_DATA;
  const roles = useMemo(() => D.ROLES, [D.ROLES]);

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Roles</h1>
          <div className="sub">Built-in and custom roles with environment scope</div>
        </div>
      </div>

      <div className="card">
        <div className="card-head">
          <h3>All roles</h3>
          <span className="sub">{roles.length} roles</span>
        </div>
        <div className="card-body tight">
          <Table>
            <thead>
              <tr>
                <Th>Name</Th>
                <Th>Description</Th>
                <Th>Scope</Th>
                <Th>Type</Th>
                <Th>Created</Th>
              </tr>
            </thead>
            <tbody>
              {roles.map((r) => (
                <tr key={r.id} className="no-hover">
                  <Td>
                    <code>{r.name}</code>
                  </Td>
                  <Td>{r.description}</Td>
                  <Td>
                    <Badge variant="info">{formatScope(r.scope)}</Badge>
                  </Td>
                  <Td>
                    <Badge variant={r.builtin ? "accent" : "info"}>
                      {r.builtin ? "built-in" : "custom"}
                    </Badge>
                  </Td>
                  <Td>{r.created}</Td>
                </tr>
              ))}
            </tbody>
          </Table>
        </div>
      </div>
    </div>
  );
}

window.RolesPage = RolesPage;
