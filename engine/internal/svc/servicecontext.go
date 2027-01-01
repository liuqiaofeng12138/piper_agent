package svc

import (
	"sync/atomic"

	"piper_agent/engine/cluster/model"
	"piper_agent/engine/db/es"
	"piper_agent/engine/db/meta"
	"piper_agent/engine/distributor"
	"piper_agent/engine/internal/config"
	"piper_agent/engine/log"
	"piper_agent/engine/notification"
	"piper_agent/engine/persistence"
)

type ServiceContext struct {
	Config  config.Config
	Meta    *meta.Store
	ES      *es.Client
	Dist    *distributor.Engine
	Persist *persistence.Persister
	LogES   *log.Appender
	Notify  *notification.Service

	ready atomic.Bool
	node  atomic.Pointer[model.NodeInfo]
}

func NewServiceContext(c config.Config) *ServiceContext {
	return &ServiceContext{Config: c}
}

func (s *ServiceContext) SetReady(v bool) {
	s.ready.Store(v)
}

func (s *ServiceContext) Ready() bool {
	return s.ready.Load()
}

func (s *ServiceContext) SetNode(n *model.NodeInfo) {
	s.node.Store(n)
}

func (s *ServiceContext) Node() *model.NodeInfo {
	return s.node.Load()
}
