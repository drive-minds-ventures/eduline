package telemetry

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	activeStudents  = prometheus.NewDesc("eduline_mobile_active_students", "Students by most recently authenticated mobile platform and build in 30 days.", []string{"platform", "version"}, nil)
	queuedDocuments = prometheus.NewDesc("eduline_ocr_queue_ready", "OCR jobs due now, excluding leased and delayed jobs.", nil, nil)
	awaitingReview  = prometheus.NewDesc("eduline_ocr_review_documents", "Current documents flagged for consultant review.", nil, nil)
)

type operations struct{ pool *pgxpool.Pool }

func (o operations) Describe(ch chan<- *prometheus.Desc) {
	ch <- activeStudents
	ch <- queuedDocuments
	ch <- awaitingReview
}

func (o operations) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// A missing measurement is safer than a zero when the query times out.
	var ready, review float64
	if err := o.pool.QueryRow(ctx, `select
 (select count(*) from app.jobs where kind='document.ocr' and done_at is null and failed_at is null and run_at<=now()),
 (select coalesce(sum(review_count),0) from app.document_review_counts)`).Scan(&ready, &review); err == nil {
		ch <- prometheus.MustNewConstMetric(queuedDocuments, prometheus.GaugeValue, ready)
		ch <- prometheus.MustNewConstMetric(awaitingReview, prometheus.GaugeValue, review)
	}
	// Deduplicate students who use both platforms. Keep rare build labels bounded.
	rows, err := o.pool.Query(ctx, `with latest as (
 select distinct on (i.account_id) i.platform, i.version
 from app.app_installs i join app.accounts a on a.id=i.account_id
 where a.kind='student' and a.deleted_at is null and i.platform in ('ios','android') and i.seen_at>=now()-interval '30 days'
 order by i.account_id,i.seen_at desc,i.platform
 ), counts as (
 select platform,version,count(*) as n,row_number() over(partition by platform order by count(*) desc,version) as pos
 from latest group by platform,version)
 select platform,case when pos<=20 then version else 'other' end,sum(n)::float8 from counts group by 1,2`)
	if err != nil {
		return
	}
	defer rows.Close()
	var samples []prometheus.Metric
	for rows.Next() {
		var platform, version string
		var count float64
		if err := rows.Scan(&platform, &version, &count); err != nil {
			return
		}
		samples = append(samples, prometheus.MustNewConstMetric(activeStudents, prometheus.GaugeValue, count, platform, version))
	}
	if rows.Err() == nil {
		for _, m := range samples {
			ch <- m
		}
	}
}
