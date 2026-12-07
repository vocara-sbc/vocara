package handler

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"

	"vocara/admin/internal/model"
	"vocara/admin/internal/repository"
	"vocara/pkg/errors"
	"vocara/pkg/response"

	"github.com/cloudwego/hertz/pkg/app"
)

// FSDirectoryHandler provides the FreeSWITCH xml_curl dynamic directory endpoint.
//
// With mod_xml_curl loaded, FS queries this endpoint in real time for extension credentials during SIP registration,
// so new extensions in tb_dn are immediately usable without synchronizing static directory XML files.
// Authentication uses a query parameter because xml_curl does not support custom headers; the token matches app.secret_key.
type FSDirectoryHandler struct {
	dnRepo        *repository.DNRepository
	agentRepo     *repository.AgentRepository
	internalToken string
	defaultTenant uint64
}

// NewFSDirectoryHandler creates an FS dynamic directory handler.
// internalToken matches app.secret_key, and defaultTenant is the default tenant for number lookups (1 in single-tenant deployments).
func NewFSDirectoryHandler(internalToken string, defaultTenant uint64) *FSDirectoryHandler {
	return &FSDirectoryHandler{
		dnRepo:        repository.NewDNRepository(),
		agentRepo:     repository.NewAgentRepository(),
		internalToken: internalToken,
		defaultTenant: defaultTenant,
	}
}

// Directory handles xml_curl directory binding callbacks using POST form fields such as action, user, and domain.
// It returns a directory XML document for an enabled extension; missing or disabled extensions return not found so FS rejects registration with 401.
func (h *FSDirectoryHandler) Directory(ctx context.Context, c *app.RequestContext) {
	// Authenticate with the query token because xml_curl cannot set custom headers.
	if string(c.Query("token")) != h.internalToken {
		c.Data(403, "text/xml; charset=utf-8", notFoundDocument())
		return
	}

	user := string(c.PostForm("user"))
	domain := string(c.PostForm("domain"))

	// The xml_curl directory binding supplies user and domain; both are required to locate the extension and its node.
	// domain identifies the FS node initiating registration (fs-sbc and fs-agent have distinct domains).
	// Without it, the realm is unknown, so return not found rather than assuming a default domain.
	if user == "" || domain == "" {
		c.Data(200, "text/xml; charset=utf-8", notFoundDocument())
		return
	}

	dn, err := h.dnRepo.GetByDNNum(ctx, h.defaultTenant, user)
	if err != nil || dn == nil || dn.Status != 1 {
		c.Data(200, "text/xml; charset=utf-8", notFoundDocument())
		return
	}

	c.Data(200, "text/xml; charset=utf-8", directoryDocument(domain, dn.DNNum, dn.DNName, dn.Password))
}

// notFoundDocument returns the xml_curl not-found response, which FS treats as an unknown user.
// The XML declaration must occupy its own line because switch_xml preprocessing skips <? lines and discards any content on the same line.
func notFoundDocument() []byte {
	return []byte("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"no\"?>\n" +
		`<document type="freeswitch/xml"><section name="result" result="not found"/></document>`)
}

// directoryDocument generates directory XML containing the standard account variables required for extension registration.
func directoryDocument(domain, user, name, password string) []byte {
	displayName := name
	if displayName == "" {
		displayName = "Agent " + user
	}

	var buf bytes.Buffer
	// Keep the XML declaration on its own line because switch_xml preprocessing skips <? lines and discards the document if the root element shares that line.
	buf.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"no\"?>\n")
	buf.WriteString(`<document type="freeswitch/xml"><section name="directory">`)
	fmt.Fprintf(&buf, `<domain name=%q>`, xmlAttr(domain))
	// The domain-level dial-string matches static directory/default.xml and is required when mod_xml_curl parses the domain.
	buf.WriteString(`<params><param name="dial-string" value="{sip_invite_domain=${dialed_domain},presence_id=${dialed_user}@${dialed_domain}}${sofia_contact(*/${dialed_user}@${dialed_domain})}"/></params>`)
	buf.WriteString(`<groups><group name="default"><users>`)
	fmt.Fprintf(&buf, `<user id=%q>`, xmlAttr(user))
	buf.WriteString(`<params>`)
	fmt.Fprintf(&buf, `<param name="password" value=%q/>`, xmlAttr(password))
	fmt.Fprintf(&buf, `<param name="vm-password" value=%q/>`, xmlAttr(user))
	buf.WriteString(`</params><variables>`)
	buf.WriteString(`<variable name="toll_allow" value="domestic,international,local"/>`)
	fmt.Fprintf(&buf, `<variable name="accountcode" value=%q/>`, xmlAttr(user))
	// Do not hard-code user_context: each node profile determines the extension dialplan context
	// (public forwarding for fs-sbc customers and default for fs-agent agents); a fixed value would override the profile and misroute the call.
	fmt.Fprintf(&buf, `<variable name="effective_caller_id_name" value=%q/>`, xmlAttr(displayName))
	fmt.Fprintf(&buf, `<variable name="effective_caller_id_number" value=%q/>`, xmlAttr(user))
	buf.WriteString(`<variable name="callgroup" value="default"/>`)
	buf.WriteString(`</variables></user>`)
	buf.WriteString(`</users></group></groups></domain></section></document>`)
	return buf.Bytes()
}

// xmlAttr escapes an XML attribute value (& < > ").
func xmlAttr(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

// ===== Agent extension information (SIP credentials for frontend sign-in) =====

// MyDnInfo contains the signed-in agent's extension information for SIP registration; only this endpoint returns the password.
type MyDnInfo struct {
	DNNum    string `json:"dn_num"`
	DNName   string `json:"dn_name"`
	Password string `json:"password"`
}

// MyDn returns the enabled extension bound to the signed-in agent, including its SIP registration password.
// New bindings contain both agent_id and agent_number, while older or partially updated rows may contain only
// one of them. tb_agent.dn_number is therefore used as an additional fallback instead of hiding the phone bar
// whenever agent_number is empty or stale. Database errors are returned to the client rather than misreported as
// "unbound". An unbound or disabled extension remains a normal state for accounts such as administrators.
func (h *FSDirectoryHandler) MyDn(ctx context.Context, c *app.RequestContext) {
	username := GetUsernameFromCtx(c)
	agentID := GetUserIDFromCtx(c)
	if username == "" && agentID == 0 {
		response.Fail(c, errors.ErrUnauthorized)
		return
	}
	tenantID := GetTenantID(ctx, c)
	if tenantID == 0 {
		tenantID = h.defaultTenant
	}

	var dn *model.DN
	var agent *model.Agent
	var err error
	if agentID > 0 {
		agent, err = h.agentRepo.GetByID(ctx, tenantID, agentID)
		if err != nil {
			if !isAdminBizCode(err, errors.CodeAgentNotFound) {
				response.Error(c, err)
				return
			}
			// A valid token can outlive its agent row. Still try the legacy
			// agent_number binding below instead of treating this as a DB failure.
			agent = nil
			err = nil
		}
		if agent != nil {
			dn, err = h.findDNForAgent(ctx, tenantID, agent)
		}
	}
	if err == nil && dn == nil && (agent == nil || agent.AgentNumber != username) {
		// Compatibility path for tokens without a numeric user ID, deleted agents,
		// or an agent row whose number differs from the signed-in JWT username.
		// Skip it when findDNForAgent already queried this exact agent number.
		var legacyDN *model.DN
		legacyDN, lookupErr := h.dnRepo.GetByAgentNum(ctx, tenantID, username)
		resolved, resolveErr := enabledDN(legacyDN, lookupErr)
		if resolveErr != nil {
			response.Error(c, resolveErr)
			return
		}
		if dn == nil {
			dn = resolved
		}
	}
	if err != nil {
		response.Error(c, err)
		return
	}
	if dn == nil {
		response.OK(c, nil)
		return
	}

	response.OK(c, &MyDnInfo{
		DNNum:    dn.DNNum,
		DNName:   dn.DNName,
		Password: dn.Password,
	})
}

// findDNForAgent resolves the agent's current extension using all three persisted
// binding representations. The agent's current dn_number wins when it points to an
// enabled extension that is unbound or belongs to the same agent; agent_id and
// agent_number then cover historical rows where that field was not maintained.
func (h *FSDirectoryHandler) findDNForAgent(ctx context.Context, tenantID uint64, agent *model.Agent) (*model.DN, error) {
	if agent.DN != "" {
		dn, err := h.dnRepo.GetByDNNum(ctx, tenantID, agent.DN)
		resolved, err := enabledDN(dn, err)
		if err != nil {
			return nil, err
		}
		if resolved != nil && dnBelongsToAgent(resolved, agent) {
			return resolved, nil
		}
	}

	dn, err := h.dnRepo.GetByAgentID(ctx, tenantID, agent.ID)
	resolved, err := enabledDN(dn, err)
	if err != nil {
		return nil, err
	}
	if resolved != nil {
		return resolved, nil
	}

	agentNumber := agent.AgentNumber
	if agentNumber == "" {
		return nil, nil
	}
	dn, err = h.dnRepo.GetByAgentNum(ctx, tenantID, agentNumber)
	return enabledDN(dn, err)
}

// enabledDN converts a not-found/disabled result to nil while preserving real DB errors.
func enabledDN(dn *model.DN, err error) (*model.DN, error) {
	if err != nil {
		if isAdminBizCode(err, errors.CodeDNNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if dn == nil || dn.Status != 1 {
		return nil, nil
	}
	return dn, nil
}

// dnBelongsToAgent rejects a stale tb_agent.dn_number that now points at another agent.
// A completely unbound DN is accepted because partial legacy updates may have cleared
// tb_dn.agent_id/agent_number while leaving the agent's selected extension intact.
func dnBelongsToAgent(dn *model.DN, agent *model.Agent) bool {
	if dn.AgentID == agent.ID {
		return true
	}
	if agent.AgentNumber != "" && dn.AgentNumber == agent.AgentNumber {
		return true
	}
	return dn.AgentID == 0 && dn.AgentNumber == ""
}

func isAdminBizCode(err error, code int) bool {
	bizErr, ok := errors.IsBizError(err)
	return ok && bizErr.Code == code
}
