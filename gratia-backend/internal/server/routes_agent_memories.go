package server

import (
	"net/http"

	"gratia/internal/docs"
	"gratia/internal/handlers"
)

func (s *Server) registerAgentMemoryRoutes(deps routeDeps) {
	s.registerRoute(http.MethodGet, "/api/v1/agent-memories", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.ListAgentMemories)), &docs.Route{
		Summary: "List shared agent memories",
		Tags:    []string{"Agent memories"},
	})
	s.registerRoute(http.MethodPost, "/api/v1/agent-memories", deps.withPerm("knowledge.upload")(http.HandlerFunc(handlers.CreateAgentMemory)), &docs.Route{
		Summary: "Create shared agent memory",
		Tags:    []string{"Agent memories"},
	})
	s.registerRoute(http.MethodGet, "/api/v1/agent-memories/{id}", deps.withPerm("knowledge.read")(http.HandlerFunc(handlers.GetAgentMemory)), nil)
	s.registerRoute(http.MethodPut, "/api/v1/agent-memories/{id}", deps.withPerm("knowledge.upload")(http.HandlerFunc(handlers.UpdateAgentMemory)), nil)
	s.registerRoute(http.MethodDelete, "/api/v1/agent-memories/{id}", deps.withPerm("knowledge.upload")(http.HandlerFunc(handlers.DeleteAgentMemory)), nil)
	s.registerRoute(http.MethodPut, "/api/v1/agent-memories/{id}/members", deps.withPerm("knowledge.upload")(http.HandlerFunc(handlers.PutAgentMemoryMembers)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/agents/{id}/memories", deps.withPerm("agents.read")(http.HandlerFunc(handlers.ListAgentMemoriesForAgent)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/agents/{id}/memory-bindings", deps.withPerm("agents.read")(http.HandlerFunc(handlers.ListAgentMemoryBindings)), nil)
	s.registerRoute(http.MethodPut, "/api/v1/agents/{id}/memory-bindings", deps.withPerm("agents.update")(http.HandlerFunc(handlers.PutAgentMemoryBindings)), nil)
	s.registerRoute(http.MethodGet, "/api/v1/admin/memory/health", deps.withPerm("settings.read")(http.HandlerFunc(handlers.GetMemoryHealth)), nil)
	s.registerRoute(http.MethodPut, "/api/v1/admin/memory/settings", deps.withPerm("settings.manage")(http.HandlerFunc(handlers.PatchMemorySettings)), nil)
}
