package server

import "net/http"

type node struct {
	ID          string `json:"id"`
	Hostname    string `json:"hostname"`
	Zone        string `json:"zone"`
	Version     string `json:"version"`
	Up          bool   `json:"up"`
	Capacity    int64  `json:"capacity"`
	DiskTotal   int64  `json:"diskTotal"`
	DiskFree    int64  `json:"diskFree"`
	ResyncQueue int64  `json:"resyncQueue"`
}

type endpoint struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

func (s *Server) cluster(w http.ResponseWriter, r *http.Request) {
	health, err := s.admin.Health(r.Context())
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	found, err := s.admin.Nodes(r.Context())
	if err != nil {
		s.upstream(w, r, err)
		return
	}
	nodes := []node{}
	for _, n := range found {
		item := node{ID: n.ID, Hostname: n.Hostname, Version: n.Version, Up: n.IsUp, ResyncQueue: n.ResyncQueue}
		if n.Role != nil {
			item.Zone = n.Role.Zone
			if n.Role.Capacity != nil {
				item.Capacity = *n.Role.Capacity
			}
		}
		if n.DataPartition != nil {
			item.DiskTotal, item.DiskFree = n.DataPartition.Total, n.DataPartition.Available
		}
		nodes = append(nodes, item)
	}
	endpoints := []endpoint{{Label: "API S3", URL: s.cfg.S3PublicURL}}
	for name, url := range s.cfg.Sites {
		endpoints = append(endpoints, endpoint{Label: "Site " + name, URL: url})
	}
	reply(w, http.StatusOK, map[string]any{
		"health": health, "nodes": nodes, "endpoints": endpoints, "replicationFactor": s.cfg.ReplicationFactor,
	})
}
