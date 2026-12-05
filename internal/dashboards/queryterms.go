package dashboards

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/queryterms"
	"github.com/slashobserve/slashobserve/pkg/spec"
)

func (st store) indexed(ctx context.Context, in newVersion) newVersion {
	terms := st.termsOf(ctx, in.spec)
	in.terms = &terms
	return in
}

func (st store) termsOf(ctx context.Context, d *spec.Dashboard) queryterms.Terms {
	return queryterms.Of(d, st.datasourceTypes(ctx))
}

func (st store) datasourceTypes(ctx context.Context) queryterms.TypeOf {
	if st.registry == nil {
		return func(string) (spec.DatasourceType, bool) { return "", false }
	}
	ctx = datasource.WithAccess(ctx, datasource.Access{System: true})
	return func(uid string) (spec.DatasourceType, bool) {
		in, err := st.registry.Describe(ctx, uid)
		if err != nil {
			return "", false
		}
		return spec.DatasourceType(in.Datasource.Type()), true
	}
}

func upsertQueryTerms(ctx context.Context, q *dbsqlc.Queries, dashboardID pgtype.UUID, version int, t queryterms.Terms) error {
	err := q.UpsertDashboardQueryTerms(ctx, dbsqlc.UpsertDashboardQueryTermsParams{
		DashboardID:     dashboardID,
		Version:         httpapi.Int32(version),
		Extractor:       queryterms.Version,
		DatasourceUids:  orEmpty(t.DatasourceUIDs),
		DatasourceTypes: orEmpty(t.DatasourceTypes),
		Metrics:         orEmpty(t.Metrics),
		MetricPrefixes:  orEmpty(t.MetricPrefixes),
		Selectors:       orEmpty(t.Selectors),
		Services:        orEmpty(t.Services),
		Tables:          orEmpty(t.Tables),
		DataPanels:      httpapi.Int32(t.DataPanels),
		Unparsed:        httpapi.Int32(t.Unparsed),
		Truncated:       t.Truncated,
	})
	if err != nil {
		return fmt.Errorf("index query terms: %w", err)
	}
	return nil
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
