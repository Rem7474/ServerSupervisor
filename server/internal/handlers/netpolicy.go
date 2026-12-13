package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/apperr"
	netpolicysvc "github.com/serversupervisor/server/internal/services/netpolicy"
)

// NetPolicyHandler translates the network policy API.
type NetPolicyHandler struct{ svc *netpolicysvc.Service }

func NewNetPolicyHandler(svc *netpolicysvc.Service) *NetPolicyHandler {
	return &NetPolicyHandler{svc: svc}
}

func netPolicyActor(c *gin.Context) netpolicysvc.Actor {
	return netpolicysvc.Actor{Username: c.GetString("username"), ClientIP: c.ClientIP()}
}

func (h *NetPolicyHandler) Overview(c *gin.Context) {
	out, err := h.svc.Overview(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *NetPolicyHandler) SeedProposals(c *gin.Context) {
	c.JSON(http.StatusOK, h.svc.SeedProposals())
}

func (h *NetPolicyHandler) ImportSeed(c *gin.Context) {
	var req struct {
		Keys []string `json:"keys"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation("invalid request body"))
		return
	}
	out, err := h.svc.ImportSeed(c.Request.Context(), netPolicyActor(c), req.Keys)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, out)
}

func (h *NetPolicyHandler) CreateZone(c *gin.Context) {
	var in netpolicysvc.ZoneInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondError(c, apperr.Validation("invalid request body"))
		return
	}
	z, err := h.svc.CreateZone(c.Request.Context(), netPolicyActor(c), in)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, z)
}

func (h *NetPolicyHandler) UpdateZone(c *gin.Context) {
	var in netpolicysvc.ZoneInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondError(c, apperr.Validation("invalid request body"))
		return
	}
	z, err := h.svc.UpdateZone(c.Request.Context(), netPolicyActor(c), c.Param("key"), in)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, z)
}

func (h *NetPolicyHandler) DeleteZone(c *gin.Context) {
	if err := h.svc.DeleteZone(c.Request.Context(), netPolicyActor(c), c.Param("key")); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *NetPolicyHandler) AddMember(c *gin.Context) {
	var in netpolicysvc.MemberInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondError(c, apperr.Validation("invalid request body"))
		return
	}
	m, err := h.svc.AddMember(c.Request.Context(), netPolicyActor(c), c.Param("key"), in)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, m)
}

func (h *NetPolicyHandler) RemoveMember(c *gin.Context) {
	if err := h.svc.RemoveMember(c.Request.Context(), netPolicyActor(c), c.Param("key"), c.Param("member_id")); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *NetPolicyHandler) CreateFlow(c *gin.Context) {
	var in netpolicysvc.FlowInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondError(c, apperr.Validation("invalid request body"))
		return
	}
	f, err := h.svc.CreateFlow(c.Request.Context(), netPolicyActor(c), in)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, f)
}

func (h *NetPolicyHandler) UpdateFlow(c *gin.Context) {
	var in netpolicysvc.FlowInput
	if err := c.ShouldBindJSON(&in); err != nil {
		respondError(c, apperr.Validation("invalid request body"))
		return
	}
	f, err := h.svc.UpdateFlow(c.Request.Context(), netPolicyActor(c), c.Param("id"), in)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, f)
}

func (h *NetPolicyHandler) ApproveFlow(c *gin.Context) {
	f, err := h.svc.ApproveFlow(c.Request.Context(), netPolicyActor(c), c.Param("id"))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, f)
}

func (h *NetPolicyHandler) DeleteFlow(c *gin.Context) {
	if err := h.svc.DeleteFlow(c.Request.Context(), netPolicyActor(c), c.Param("id")); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// NPMStatus returns the result of the latest NPM flow reconciliation.
func (h *NetPolicyHandler) NPMStatus(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"last_sync": h.svc.LastNPMSync()})
}

// SyncNPM reconciles the flows derived from NPM now.
func (h *NetPolicyHandler) SyncNPM(c *gin.Context) {
	res, err := h.svc.SyncNPM(c.Request.Context(), netPolicyActor(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// Compliance lists the gaps between the policy and the reported state.
func (h *NetPolicyHandler) Compliance(c *gin.Context) {
	out, err := h.svc.Compliance(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

// AckFinding accepts a finding, with a mandatory reason.
func (h *NetPolicyHandler) AckFinding(c *gin.Context) {
	var req struct {
		Code    string `json:"code"`
		Subject string `json:"subject"`
		Reason  string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, apperr.Validation("invalid request body"))
		return
	}
	if err := h.svc.AckFinding(c.Request.Context(), netPolicyActor(c), req.Code, req.Subject, req.Reason); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// UnackFinding withdraws an acknowledgement.
func (h *NetPolicyHandler) UnackFinding(c *gin.Context) {
	if err := h.svc.UnackFinding(c.Request.Context(), netPolicyActor(c), c.Query("code"), c.Query("subject")); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
