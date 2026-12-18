package handler

import (
	"errors"
	"testing"

	"vocara/admin/internal/model"
	bizerrors "vocara/pkg/errors"
)

func TestDNBelongsToAgent(t *testing.T) {
	agent := &model.Agent{
		BaseModel:   model.BaseModel{ID: 7},
		AgentNumber: "1007",
	}

	tests := []struct {
		name string
		dn   *model.DN
		want bool
	}{
		{
			name: "numeric agent id matches",
			dn:   &model.DN{AgentID: 7, AgentNumber: "stale-number"},
			want: true,
		},
		{
			name: "agent number matches after id changed",
			dn:   &model.DN{AgentID: 99, AgentNumber: "1007"},
			want: true,
		},
		{
			name: "legacy unbound row accepts agent current dn",
			dn:   &model.DN{AgentID: 0, AgentNumber: ""},
			want: true,
		},
		{
			name: "dn belongs to another agent",
			dn:   &model.DN{AgentID: 8, AgentNumber: "1008"},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := dnBelongsToAgent(tt.dn, agent); got != tt.want {
				t.Fatalf("dnBelongsToAgent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEnabledDN(t *testing.T) {
	enabled := &model.DN{Status: 1}
	disabled := &model.DN{Status: 0}
	dbErr := bizerrors.WrapWithCode(errors.New("database unavailable"), bizerrors.CodeDBError, bizerrors.MsgDBError)

	tests := []struct {
		name    string
		dn      *model.DN
		err     error
		wantDN  *model.DN
		wantErr bool
	}{
		{name: "enabled", dn: enabled, wantDN: enabled},
		{name: "disabled", dn: disabled},
		{name: "not found", err: bizerrors.ErrDNNotFound},
		{name: "database error", err: dbErr, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := enabledDN(tt.dn, tt.err)
			if (err != nil) != tt.wantErr {
				t.Fatalf("enabledDN() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.wantDN {
				t.Fatalf("enabledDN() = %p, want %p", got, tt.wantDN)
			}
		})
	}
}
