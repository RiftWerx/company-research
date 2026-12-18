package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/riftwerx/company-research/internal/cache"
	"github.com/riftwerx/company-research/internal/companyhouse"
	"github.com/riftwerx/company-research/internal/result"
)

func TestCompanyBriefCanonicalNumber(t *testing.T) {
	t.Parallel()

	runRoundTrip := func(t *testing.T, input, canonical string) {
		t.Helper()

		// Arrange
		const docURL = "https://document-api.company-information.service.gov.uk/document/abc123"
		ctx := context.Background()
		fc, err := cache.New(cache.Config{BaseDir: t.TempDir()})
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, fc.Close()) })
		localPath, size, err := fc.Put(ctx, canonical, "abc123", "application/pdf", "", strings.NewReader("PDF"))
		require.NoError(t, err)

		svc := &mockCHService{}
		svc.On("GetCompanyProfile", mock.Anything, input).Return(&companyhouse.CompanyProfile{CompanyNumber: canonical}, nil).Once()
		svc.On("GetFilingHistory", mock.Anything, canonical, companyhouse.ListFilingsOptions{
			Category: companyhouse.CategoryAccounts, ItemsPerPage: 1,
		}).Return([]companyhouse.Filing{{TransactionID: "accounts", Type: "AA", DocumentURL: docURL}}, nil).Once()
		svc.On("GetFilingHistory", mock.Anything, canonical, companyhouse.ListFilingsOptions{
			Category: companyhouse.CategoryConfirmationStatement, ItemsPerPage: 1,
		}).Return([]companyhouse.Filing{}, nil).Once()
		svc.On("GetFilingHistory", mock.Anything, canonical, companyhouse.ListFilingsOptions{
			ItemsPerPage: defaultBriefRecentLimit + briefRecentFetchPadding,
		}).Return([]companyhouse.Filing{}, nil).Once()
		svc.On("GetCharges", mock.Anything, canonical).Return(nil, companyhouse.ErrNotFound).Once()
		svc.On("GetPersonsWithSignificantControl", mock.Anything, canonical).Return(nil, companyhouse.ErrNotFound).Once()
		svc.On("GetInsolvencyCases", mock.Anything, canonical).Return(nil, companyhouse.ErrNotFound).Once()
		defer svc.AssertExpectations(t)
		srv := New(svc, fc)

		// Act
		brief, err := callTool(srv.handleGetCompanyBrief, map[string]any{"ch_number": input})

		// Assert
		require.NoError(t, err)
		require.NotNil(t, brief)
		require.False(t, isToolError(brief))
		var got result.CompanyBriefResult
		require.NoError(t, json.Unmarshal([]byte(resultText(brief)), &got))
		require.NotNil(t, got.LatestAccounts)
		require.NotEmpty(t, got.LatestAccounts.DocumentID)
		assert.Equal(t, result.CompanyBriefResult{
			Profile:        result.ProfileResult{CHNumber: canonical, SICCodes: []string{}},
			LatestAccounts: &result.FilingResult{DocumentID: got.LatestAccounts.DocumentID, Type: "AA"},
			RecentFilings:  []result.FilingResult{},
		}, got)
		var fields map[string]json.RawMessage
		require.NoError(t, json.Unmarshal([]byte(resultText(brief)), &fields))
		assert.NotContains(t, fields, "latest_confirmation_statement")
		assert.NotContains(t, fields, "active_charges")
		assert.NotContains(t, fields, "active_psc")
		assert.NotContains(t, fields, "insolvency_cases")
		assert.JSONEq(t, `[]`, string(fields["recent_filings"]))

		// Arrange
		fetchArgs := map[string]any{
			"ch_number": got.Profile.CHNumber, "document_id": got.LatestAccounts.DocumentID,
		}

		// Act
		fetch, err := callTool(srv.handleFetchFiling, fetchArgs)

		// Assert
		require.NoError(t, err)
		require.NotNil(t, fetch)
		require.False(t, isToolError(fetch))
		var fetched result.FetchResult
		require.NoError(t, json.Unmarshal([]byte(resultText(fetch)), &fetched))
		assert.Equal(t, result.FetchResult{
			DocumentID: got.LatestAccounts.DocumentID, LocalPath: localPath, ContentType: "application/pdf", FileSizeBytes: size, Source: "cache",
		}, fetched)
	}

	t.Run("should fetch brief documents using the padded profile number", func(t *testing.T) {
		t.Parallel()
		runRoundTrip(t, "445790", "00445790")
	})
	t.Run("should fetch brief documents using the uppercase letter-prefixed profile number", func(t *testing.T) {
		t.Parallel()
		runRoundTrip(t, "sc123456", "SC123456")
	})
	t.Run("should reject an invalid profile number before accessing the cache", func(t *testing.T) {
		t.Parallel()

		// Arrange
		svc := &mockCHService{}
		svc.On("GetCompanyProfile", mock.Anything, "445790").Return(&companyhouse.CompanyProfile{CompanyNumber: "../bad"}, nil).Once()
		defer svc.AssertExpectations(t)
		srv := newTestServer(svc)

		// Act
		brief, err := callTool(srv.handleGetCompanyBrief, map[string]any{"ch_number": "445790"})

		// Assert
		require.EqualError(t, err, "get company brief: profile contains an invalid company number")
		assert.Nil(t, brief)
	})
}
