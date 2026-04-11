# agentkeeper

Agentkeeper provides secure secret-access capabilities to AI agents through MCP servers, skills, and brokered APIs without exposing secret-store internals to the client.

The project is intended to sit between AI agents and secret backends, validate agent identity and entitlements, and return only the secrets each agent is allowed to access. The design keeps client flows simple while preserving strong security boundaries, centralized policy control, and flexibility to support multiple secret providers such as OpenBao, cloud-native secret services, and local encrypted stores.
