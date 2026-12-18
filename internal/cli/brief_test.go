package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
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
		ctx := context.Background()
		fc, err := cache.New(cache.Config{BaseDir: t.TempDir()})
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, fc.Close()) })
		localPath, size, err := fc.Put(ctx, canonical, chDocID, "application/pdf", "", strings.NewReader("PDF"))
		require.NoError(t, err)

		svc := &mockCHSvc{}
		svc.On("GetCompanyProfile", mock.Anything, input).Return(&companyhouse.CompanyProfile{CompanyNumber: canonical}, nil).Once()
		svc.On("GetFilingHistory", mock.Anything, canonical, companyhouse.ListFilingsOptions{
			Category: companyhouse.CategoryAccounts, ItemsPerPage: 1,
		}).Return([]companyhouse.Filing{{TransactionID: "accounts", Type: "AA", DocumentURL: chDocURL}}, nil).Once()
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

		var briefBuf bytes.Buffer
		brief := &GetCompanyBriefCmd{CHNumber: input, out: &briefBuf}

		// Act
		err = brief.Run(ctx, svc, fc)

		// Assert
		require.NoError(t, err)
		var got result.CompanyBriefResult
		require.NoError(t, json.Unmarshal(briefBuf.Bytes(), &got))
		require.NotNil(t, got.LatestAccounts)
		require.NotEmpty(t, got.LatestAccounts.DocumentID)
		assert.Equal(t, result.CompanyBriefResult{
			Profile:        result.ProfileResult{CHNumber: canonical, SICCodes: []string{}},
			LatestAccounts: &result.FilingResult{DocumentID: got.LatestAccounts.DocumentID, Type: "AA"},
			RecentFilings:  []result.FilingResult{},
		}, got)
		var fields map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(briefBuf.Bytes(), &fields))
		assert.NotContains(t, fields, "latest_confirmation_statement")
		assert.NotContains(t, fields, "active_charges")
		assert.NotContains(t, fields, "active_psc")
		assert.NotContains(t, fields, "insolvency_cases")
		assert.JSONEq(t, `[]`, string(fields["recent_filings"]))

		// Arrange
		var fetchBuf bytes.Buffer
		fetch := &FetchFilingCmd{CHNumber: got.Profile.CHNumber, DocumentID: got.LatestAccounts.DocumentID, out: &fetchBuf}

		// Act
		err = fetch.Run(ctx, svc, fc)

		// Assert
		require.NoError(t, err)
		var fetched result.FetchResult
		require.NoError(t, json.Unmarshal(fetchBuf.Bytes(), &fetched))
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
		svc := &mockCHSvc{}
		svc.On("GetCompanyProfile", mock.Anything, "445790").Return(&companyhouse.CompanyProfile{CompanyNumber: "../bad"}, nil).Once()
		defer svc.AssertExpectations(t)
		cmd := &GetCompanyBriefCmd{CHNumber: "445790", out: io.Discard}

		// Act
		err := cmd.Run(context.Background(), svc, &mockFilingCache{})

		// Assert
		assert.EqualError(t, err, "get company brief: profile contains an invalid company number")
	})
}
