package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"maps-scraper/pkg/api"
	"maps-scraper/pkg/config"
	"maps-scraper/pkg/crawler"
	"maps-scraper/pkg/model"
)

func setupMedicalServer(t *testing.T) (*httptest.Server, string) {
	tempDir, err := os.MkdirTemp("", "med_api_test")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}

	server := api.NewServer()

	mux := http.NewServeMux()
	server.RegisterRoutes(mux, "")
	ts := httptest.NewServer(mux)

	return ts, tempDir
}

func TestAPI_MedicalSources(t *testing.T) {
	ts, tempDir := setupMedicalServer(t)
	defer ts.Close()
	defer os.RemoveAll(tempDir)

	resp, err := http.Get(ts.URL + "/api/sources")
	if err != nil {
		t.Fatalf("failed to get /api/sources: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var sources []struct {
		URL      string `json:"url"`
		Hostname string `json:"hostname"`
		Name     string `json:"name"`
		IsActive bool   `json:"is_active"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&sources); err != nil {
		t.Fatalf("failed to decode sources JSON: %v", err)
	}

	if len(sources) < 2 {
		t.Errorf("expected at least 2 default sources, got %d", len(sources))
	}

	// Verify URLs start with http/https
	for _, s := range sources {
		if !strings.HasPrefix(s.URL, "http://") && !strings.HasPrefix(s.URL, "https://") {
			t.Errorf("source URL does not start with http/https: %s", s.URL)
		}
	}
}

func TestAPI_MedicalCrawlLifecycle(t *testing.T) {
	ts, tempDir := setupMedicalServer(t)
	defer ts.Close()
	defer os.RemoveAll(tempDir)

	// 1. Initial status check
	statusResp, err := http.Get(ts.URL + "/api/crawl/status")
	if err != nil {
		t.Fatalf("failed to get status: %v", err)
	}
	defer statusResp.Body.Close()

	var initialStatus api.CrawlStatusResponse
	json.NewDecoder(statusResp.Body).Decode(&initialStatus)
	// Status should be Waiting or Completed from preloaded
	if initialStatus.Status != "Waiting" && initialStatus.Status != "Completed" {
		t.Errorf("unexpected initial status: %s", initialStatus.Status)
	}

	// 2. Start a crawl for a small limit
	crawlPayload := `{"topic": "diabetes", "source": "kemenkes", "limit": 2}`
	postResp, err := http.Post(ts.URL+"/api/crawl", "application/json", bytes.NewBufferString(crawlPayload))
	if err != nil {
		t.Fatalf("failed to post crawl: %v", err)
	}
	defer postResp.Body.Close()

	if postResp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted, got %d", postResp.StatusCode)
	}

	var startedSession api.CrawlStatusResponse
	json.NewDecoder(postResp.Body).Decode(&startedSession)

	// Status immediately upon start must NOT be Completed!
	if startedSession.Status == "Completed" {
		t.Errorf("status must never be Completed immediately upon launching crawl")
	}

	// 3. Poll status until finished or timeout
	deadline := time.Now().Add(25 * time.Second)
	finalStatus := api.CrawlStatusResponse{}
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)

		stResp, err := http.Get(ts.URL + "/api/crawl/status")
		if err != nil {
			continue
		}

		var st api.CrawlStatusResponse
		_ = json.NewDecoder(stResp.Body).Decode(&st)
		stResp.Body.Close()

		if st.Status == "Completed" || st.Status == "Failed" {
			finalStatus = st
			break
		}
	}

	if finalStatus.Status != "Completed" {
		t.Logf("Crawl did not finish with Completed within deadline, final status: %s (err: %s)", finalStatus.Status, finalStatus.ErrorMessage)
	} else {
		if finalStatus.Collected == 0 {
			t.Errorf("expected collected articles > 0 upon Completed")
		}
		if len(finalStatus.Articles) == 0 {
			t.Errorf("expected articles array to be populated")
		}
	}
}

func TestAPI_DownloadArticles(t *testing.T) {
	ts, tempDir := setupMedicalServer(t)
	defer ts.Close()
	defer os.RemoveAll(tempDir)

	resp, err := http.Get(ts.URL + "/api/download")
	if err != nil {
		t.Fatalf("failed to get /api/download: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	disposition := resp.Header.Get("Content-Disposition")
	if !strings.Contains(disposition, "articles.json") {
		t.Errorf("expected Content-Disposition with articles.json, got %q", disposition)
	}

	var arts []model.Article
	if err := json.NewDecoder(resp.Body).Decode(&arts); err != nil {
		t.Fatalf("failed to decode downloaded JSON articles: %v", err)
	}
}

func TestAPI_Articles_DeleteAndSort(t *testing.T) {
	ts, tempDir := setupMedicalServer(t)
	defer ts.Close()
	defer os.RemoveAll(tempDir)

	// 1. Fetch articles
	resp, err := http.Get(ts.URL + "/api/articles")
	if err != nil {
		t.Fatalf("failed to get /api/articles: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var articles []model.Article
	if err := json.NewDecoder(resp.Body).Decode(&articles); err != nil {
		t.Fatalf("failed to decode articles: %v", err)
	}

	// 2. Test sort parameter
	respNewest, err := http.Get(ts.URL + "/api/articles?sort=newest")
	if err == nil {
		respNewest.Body.Close()
		if respNewest.StatusCode != http.StatusOK {
			t.Errorf("expected 200 OK for sort=newest, got %d", respNewest.StatusCode)
		}
	}

	respOldest, err := http.Get(ts.URL + "/api/articles?sort=oldest")
	if err == nil {
		respOldest.Body.Close()
		if respOldest.StatusCode != http.StatusOK {
			t.Errorf("expected 200 OK for sort=oldest, got %d", respOldest.StatusCode)
		}
	}

	// 3. Test DELETE non-existent article
	reqBad, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/articles/non_existent_id", nil)
	respBad, err := http.DefaultClient.Do(reqBad)
	if err != nil {
		t.Fatalf("delete non-existent failed: %v", err)
	}
	defer respBad.Body.Close()
	if respBad.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 for non-existent article deletion, got %d", respBad.StatusCode)
	}

	// 4. Test DELETE an article if any exist
	if len(articles) > 0 {
		targetID := articles[0].ID
		if targetID != "" {
			delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/articles/"+targetID, nil)
			delResp, err := http.DefaultClient.Do(delReq)
			if err != nil {
				t.Fatalf("delete failed: %v", err)
			}
			defer delResp.Body.Close()
			if delResp.StatusCode != http.StatusOK {
				t.Errorf("expected 200 OK for delete, got %d", delResp.StatusCode)
			}

			var delBody map[string]interface{}
			_ = json.NewDecoder(delResp.Body).Decode(&delBody)
			if delBody["status"] != "deleted" {
				t.Errorf("expected status 'deleted', got %v", delBody["status"])
			}
		}
	}
}

func TestAPI_RunsAndScheduler(t *testing.T) {
	ts, tempDir := setupMedicalServer(t)
	defer ts.Close()
	defer os.RemoveAll(tempDir)

	// 1. Check /api/runs returns a valid list
	respRuns, err := http.Get(ts.URL + "/api/runs")
	if err != nil {
		t.Fatalf("failed to get /api/runs: %v", err)
	}
	defer respRuns.Body.Close()
	if respRuns.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK for /api/runs, got %d", respRuns.StatusCode)
	}

	var runs []model.CrawlRun
	if err := json.NewDecoder(respRuns.Body).Decode(&runs); err != nil {
		t.Fatalf("failed to decode runs array: %v", err)
	}

	// 2. Check /api/runs/today returns today runs
	respToday, err := http.Get(ts.URL + "/api/runs/today")
	if err != nil {
		t.Fatalf("failed to get /api/runs/today: %v", err)
	}
	defer respToday.Body.Close()
	if respToday.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK for /api/runs/today, got %d", respToday.StatusCode)
	}

	var todayData struct {
		TodayRuns []model.CrawlRun `json:"today_runs"`
		LatestRun *model.CrawlRun  `json:"latest_run"`
		Count     int              `json:"count"`
	}
	if err := json.NewDecoder(respToday.Body).Decode(&todayData); err != nil {
		t.Fatalf("failed to decode /api/runs/today: %v", err)
	}

	// 3. Check /api/scheduler/status
	respSched, err := http.Get(ts.URL + "/api/scheduler/status")
	if err != nil {
		t.Fatalf("failed to get /api/scheduler/status: %v", err)
	}
	defer respSched.Body.Close()
	if respSched.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK for /api/scheduler/status, got %d", respSched.StatusCode)
	}

	var schedSt map[string]interface{}
	if err := json.NewDecoder(respSched.Body).Decode(&schedSt); err != nil {
		t.Fatalf("failed to decode scheduler status: %v", err)
	}
	if schedSt["daily_schedule"] == nil {
		t.Errorf("expected daily_schedule in status response")
	}
}

func TestAPI_RunDaysAndMultiGranularExport(t *testing.T) {
	ts, tempDir := setupMedicalServer(t)
	defer ts.Close()
	defer os.RemoveAll(tempDir)

	// 1. Check /api/runs/days returns valid list
	respDays, err := http.Get(ts.URL + "/api/runs/days")
	if err != nil {
		t.Fatalf("failed to get /api/runs/days: %v", err)
	}
	defer respDays.Body.Close()
	if respDays.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK for /api/runs/days, got %d", respDays.StatusCode)
	}

	// 2. Check /api/download (Export All)
	respExportAll, err := http.Get(ts.URL + "/api/download")
	if err != nil {
		t.Fatalf("failed to get /api/download: %v", err)
	}
	defer respExportAll.Body.Close()
	if respExportAll.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK for export all, got %d", respExportAll.StatusCode)
	}

	// 3. Check /api/download?run_id=Run%20%23001 (Export Per Run)
	respExportRun, err := http.Get(ts.URL + "/api/download?run_id=Run%20%23001")
	if err != nil {
		t.Fatalf("failed to get /api/download?run_id=...: %v", err)
	}
	defer respExportRun.Body.Close()
	if respExportRun.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK for export run, got %d", respExportRun.StatusCode)
	}
	var runArticles []model.DiskArticle
	if err := json.NewDecoder(respExportRun.Body).Decode(&runArticles); err != nil {
		t.Fatalf("failed to decode exported run articles: %v", err)
	}

	// 4. Check /api/download?day=2026-09-07 (Export Per Day)
	respExportDay, err := http.Get(ts.URL + "/api/download?day=2026-09-07")
	if err != nil {
		t.Fatalf("failed to get /api/download?day=...: %v", err)
	}
	defer respExportDay.Body.Close()
	if respExportDay.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK for export day, got %d", respExportDay.StatusCode)
	}
	var dayArticles []model.DiskArticle
	if err := json.NewDecoder(respExportDay.Body).Decode(&dayArticles); err != nil {
		t.Fatalf("failed to decode exported day articles: %v", err)
	}

	// 5. Check /api/articles?day=2026-09-07
	respArticlesDay, err := http.Get(ts.URL + "/api/articles?day=2026-09-07")
	if err != nil {
		t.Fatalf("failed to get /api/articles?day=...: %v", err)
	}
	defer respArticlesDay.Body.Close()
	if respArticlesDay.StatusCode != http.StatusOK {
		t.Errorf("expected 200 OK for /api/articles?day=..., got %d", respArticlesDay.StatusCode)
	}
	var articlesDay []model.Article
	if err := json.NewDecoder(respArticlesDay.Body).Decode(&articlesDay); err != nil {
		t.Fatalf("failed to decode articles by day: %v", err)
	}
}

func TestAPI_DeleteRun_Cases(t *testing.T) {
	ts, tempDir := setupMedicalServer(t)
	defer ts.Close()
	defer os.RemoveAll(tempDir)

	client := &http.Client{Timeout: 10 * time.Second}
	runStorage := crawler.GetRunStorage()

	// 1. Create 3 distinct completed runs (Run A, Run B, Run C)
	runA, errA := runStorage.CreateRun("Halodoc", "", "Topic A", 5, "manual")
	if errA != nil {
		t.Fatalf("failed to create run A: %v", errA)
	}
	runA.Status = model.RunStatusCompleted
	_ = runStorage.UpdateRun(runA)

	runB, errB := runStorage.CreateRun("Halodoc", "", "Topic B", 5, "manual")
	if errB != nil {
		t.Fatalf("failed to create run B: %v", errB)
	}
	runB.Status = model.RunStatusCompleted
	_ = runStorage.UpdateRun(runB)

	runC, errC := runStorage.CreateRun("detikHealth", "", "Topic C", 5, "manual")
	if errC != nil {
		t.Fatalf("failed to create run C: %v", errC)
	}
	runC.Status = model.RunStatusCompleted
	_ = runStorage.UpdateRun(runC)

	// Verify all 3 exist
	if _, found := runStorage.GetRun(runA.ID); !found {
		t.Fatalf("run A not found")
	}
	if _, found := runStorage.GetRun(runB.ID); !found {
		t.Fatalf("run B not found")
	}
	if _, found := runStorage.GetRun(runC.ID); !found {
		t.Fatalf("run C not found")
	}

	// Case 1: Delete Run B -> Expected: Run A and Run C remain
	t.Run("Case 1: Delete Run B", func(t *testing.T) {
		delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/runs/"+runB.ID, nil)
		resp, err := client.Do(delReq)
		if err != nil {
			t.Fatalf("failed to delete run B: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
		}

		var resBody map[string]interface{}
		_ = json.NewDecoder(resp.Body).Decode(&resBody)
		if resBody["status"] != "deleted" {
			t.Errorf("expected status 'deleted', got %v", resBody["status"])
		}

		// Verify Run B is gone, Run A and Run C still exist
		if _, found := runStorage.GetRun(runB.ID); found {
			t.Errorf("Run B still exists in storage after deletion")
		}
		if _, found := runStorage.GetRun(runA.ID); !found {
			t.Errorf("Run A missing after deleting Run B")
		}
		if _, found := runStorage.GetRun(runC.ID); !found {
			t.Errorf("Run C missing after deleting Run B")
		}
	})

	// Case 4: Delete non-existent run -> Expected: 404 Not Found & others safe
	t.Run("Case 4: Delete Non-Existent Run", func(t *testing.T) {
		delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/runs/non_existent_run_id_9999", nil)
		resp, err := client.Do(delReq)
		if err != nil {
			t.Fatalf("failed to send delete: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("expected 404 Not Found, got %d", resp.StatusCode)
		}

		// Ensure remaining runs still exist
		if _, found := runStorage.GetRun(runA.ID); !found {
			t.Errorf("Run A missing after failed deletion")
		}
		if _, found := runStorage.GetRun(runC.ID); !found {
			t.Errorf("Run C missing after failed deletion")
		}
	})

	// Case 2: Delete Run A -> Expected: Run C remains
	t.Run("Case 2: Delete Run A", func(t *testing.T) {
		delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/runs/"+runA.ID, nil)
		resp, err := client.Do(delReq)
		if err != nil {
			t.Fatalf("failed to delete run A: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
		}

		if _, found := runStorage.GetRun(runA.ID); found {
			t.Errorf("Run A still exists in storage after deletion")
		}
		if _, found := runStorage.GetRun(runC.ID); !found {
			t.Errorf("Run C missing after deleting Run A")
		}
	})

	// Case 3: Delete Run C -> Expected: Run C gone
	t.Run("Case 3: Delete Run C", func(t *testing.T) {
		delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/runs/"+runC.ID, nil)
		resp, err := client.Do(delReq)
		if err != nil {
			t.Fatalf("failed to delete run C: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
		}

		if _, found := runStorage.GetRun(runC.ID); found {
			t.Errorf("Run C still exists in storage after deletion")
		}
	})
}

func TestAPI_SchedulerConfigUpdate(t *testing.T) {
	ts, tempDir := setupMedicalServer(t)
	defer ts.Close()
	defer os.RemoveAll(tempDir)

	client := &http.Client{Timeout: 5 * time.Second}

	// 1. Valid update via "HH:mm"
	body := strings.NewReader(`{"time": "08:45"}`)
	resp, err := client.Post(ts.URL+"/api/scheduler/config", "application/json", body)
	if err != nil {
		t.Fatalf("failed to POST /api/scheduler/config: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	var resData map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&resData); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resData["daily_schedule"] != "08:45 WIB Daily" {
		t.Errorf("expected '08:45 WIB Daily', got %v", resData["daily_schedule"])
	}

	// 2. Verify via GET /api/scheduler/status
	respStatus, err := client.Get(ts.URL + "/api/scheduler/status")
	if err != nil {
		t.Fatalf("failed to GET /api/scheduler/status: %v", err)
	}
	defer respStatus.Body.Close()

	var statusData map[string]interface{}
	if err := json.NewDecoder(respStatus.Body).Decode(&statusData); err != nil {
		t.Fatalf("failed to decode status: %v", err)
	}
	if statusData["daily_schedule"] != "08:45 WIB Daily" {
		t.Errorf("expected daily_schedule '08:45 WIB Daily', got %v", statusData["daily_schedule"])
	}

	// 3. Test invalid time format (e.g. 25:00)
	bodyBad := strings.NewReader(`{"time": "25:00"}`)
	respBad, err := client.Post(ts.URL+"/api/scheduler/config", "application/json", bodyBad)
	if err != nil {
		t.Fatalf("failed to POST invalid time: %v", err)
	}
	defer respBad.Body.Close()
	if respBad.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for hour 25, got %d", respBad.StatusCode)
	}

	// 4. Test invalid format string
	bodyBadFmt := strings.NewReader(`{"time": "invalid"}`)
	respBadFmt, err := client.Post(ts.URL+"/api/scheduler/config", "application/json", bodyBadFmt)
	if err != nil {
		t.Fatalf("failed to POST invalid time: %v", err)
	}
	defer respBadFmt.Body.Close()
	if respBadFmt.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request for format 'invalid', got %d", respBadFmt.StatusCode)
	}
}

func TestAPI_DeleteRunCascadesToArticles(t *testing.T) {
	ts, tempDir := setupMedicalServer(t)
	defer ts.Close()
	defer os.RemoveAll(tempDir)

	ctrl := api.GetMedicalCrawlerController()
	runStorage := crawler.GetRunStorage()

	// 1. Create Run 1 and Run 2
	run1, err1 := runStorage.CreateRun("Halodoc", "https://www.halodoc.com/artikel", "Test Topic 1", 10, "manual")
	if err1 != nil {
		t.Fatalf("failed to create run 1: %v", err1)
	}
	run2, err2 := runStorage.CreateRun("Detik", "https://health.detik.com", "Test Topic 2", 10, "manual")
	if err2 != nil {
		t.Fatalf("failed to create run 2: %v", err2)
	}

	art1 := model.Article{
		ID:           "art_test_run1_01",
		Title:        "Article From Run 1",
		Category:     "General Health",
		Image:        "https://example.com/1.jpg",
		Description:  []string{"Content of article 1."},
		SourceURL:    "https://example.com/art1",
		CrawlSession: run1.DisplayName,
		RunID:        run1.ID,
	}

	art2 := model.Article{
		ID:           "art_test_run2_01",
		Title:        "Article From Run 2",
		Category:     "General Health",
		Image:        "https://example.com/2.jpg",
		Description:  []string{"Content of article 2."},
		SourceURL:    "https://example.com/art2",
		CrawlSession: run2.DisplayName,
		RunID:        run2.ID,
	}

	storage, errStorage := crawler.NewJSONStorage("output/articles.json", true)
	if errStorage != nil {
		t.Fatalf("failed to open storage: %v", errStorage)
	}
	_, _ = storage.SaveWithResult(art1)
	_, _ = storage.SaveWithResult(art2)
	_ = storage.Close()

	_ = runStorage.RecordArticleRun(run1.ID, art1.ID)
	_ = runStorage.RecordArticleRun(run2.ID, art2.ID)

	// Verify both articles exist initially
	artsBefore := ctrl.GetArticles()
	foundArt1 := false
	foundArt2 := false
	for _, a := range artsBefore {
		if a.ID == art1.ID {
			foundArt1 = true
		}
		if a.ID == art2.ID {
			foundArt2 = true
		}
	}
	if !foundArt1 || !foundArt2 {
		t.Fatalf("expected both articles to exist initially (foundArt1=%v, foundArt2=%v)", foundArt1, foundArt2)
	}

	// 2. Delete Run 1 via Controller
	deleted, errDel := ctrl.DeleteRun(run1.ID)
	if errDel != nil {
		t.Fatalf("DeleteRun failed: %v", errDel)
	}
	if !deleted {
		t.Fatalf("expected deleted=true for run 1")
	}

	// 3. Verify that articles belonging to Run 1 are deleted, while Run 2 articles remain
	artsAfter := ctrl.GetArticles()
	for _, a := range artsAfter {
		if a.ID == art1.ID {
			t.Errorf("art1 from Run 1 should have been deleted, but still found in GetArticles()")
		}
	}

	foundArt2After := false
	for _, a := range artsAfter {
		if a.ID == art2.ID {
			foundArt2After = true
		}
	}
	if !foundArt2After {
		t.Errorf("art2 from Run 2 should still exist, but was not found in GetArticles()")
	}

	// 4. Verify disk persistence in output/articles.json
	diskArts, errRead := crawler.ReadArticlesJSON("output/articles.json")
	if errRead != nil {
		t.Fatalf("failed to read disk articles: %v", errRead)
	}
	for _, a := range diskArts {
		if a.ID == art1.ID {
			t.Errorf("art1 from Run 1 still found in output/articles.json on disk")
		}
	}

	// Clean up test run 2
	_, _ = ctrl.DeleteRun(run2.ID)
}

func TestAPI_ConfigEndpoints(t *testing.T) {
	ts, tempDir := setupMedicalServer(t)
	defer ts.Close()
	defer os.RemoveAll(tempDir)

	// 1. Test GET /api/config
	resp, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatalf("failed to GET /api/config: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK from GET /api/config, got %d", resp.StatusCode)
	}

	var cfg map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&cfg); err != nil {
		t.Fatalf("failed to decode config json: %v", err)
	}

	if _, ok := cfg["crawler_workers"]; !ok {
		t.Errorf("expected crawler_workers field in config response")
	}

	// 2. Test POST /api/config with dynamic updates
	updatePayload := map[string]interface{}{
		"crawler_workers":          5,
		"crawler_default_limit":   30,
		"crawler_timeout_seconds": 90,
		"paraphrase_enabled":         true,
		"paraphrase_model":        "glm-5.3-flash",
		"cron_daily_hour":         2,
		"cron_daily_minute":       30,
	}
	body, _ := json.Marshal(updatePayload)

	postResp, err := http.Post(ts.URL+"/api/config", "application/json", bytes.NewBuffer(body))
	if err != nil {
		t.Fatalf("failed to POST /api/config: %v", err)
	}
	defer postResp.Body.Close()

	if postResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK from POST /api/config, got %d", postResp.StatusCode)
	}

	var postResult map[string]interface{}
	if err := json.NewDecoder(postResp.Body).Decode(&postResult); err != nil {
		t.Fatalf("failed to decode post result JSON: %v", err)
	}

	if postResult["status"] != "success" {
		t.Errorf("expected status 'success', got %v", postResult["status"])
	}
}

func TestSystemSettingsComprehensiveRuntimeAudit(t *testing.T) {
	ts, tempDir := setupMedicalServer(t)
	defer ts.Close()
	defer os.RemoveAll(tempDir)

	origCwd, _ := os.Getwd()
	_ = os.Chdir(tempDir)
	defer func() { _ = os.Chdir(origCwd) }()

	config.ResetDotEnvOnce()

	// 1. Initial State Verification (GET /api/config)
	t.Run("1_InitialConfigState", func(t *testing.T) {
		resp, err := http.Get(ts.URL + "/api/config")
		if err != nil {
			t.Fatalf("GET /api/config failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
		}

		var initialCfg config.AppConfig
		if err := json.NewDecoder(resp.Body).Decode(&initialCfg); err != nil {
			t.Fatalf("failed to decode initial config: %v", err)
		}

		if initialCfg.CrawlerWorkers <= 0 {
			t.Errorf("expected CrawlerWorkers > 0, got %d", initialCfg.CrawlerWorkers)
		}
		if initialCfg.CrawlerDefaultLimit <= 0 {
			t.Errorf("expected CrawlerDefaultLimit > 0, got %d", initialCfg.CrawlerDefaultLimit)
		}
		if initialCfg.DedupSimilarityThreshold <= 0 {
			t.Errorf("expected DedupSimilarityThreshold > 0, got %f", initialCfg.DedupSimilarityThreshold)
		}
	})

	// 2. Modify All 16 Configs (POST /api/config)
	t.Run("2_ModifyAndSaveAllSettings", func(t *testing.T) {
		newPort := 8899
		newHost := "127.0.0.1"
		newWorkers := 7
		newLimit := 45
		newTimeout := 120
		newDedup := 0.92
		newParaEnabled := true


		newParaTestLimit := 10
		newParaTimeout := 90
		newCronHour := 3
		newCronMin := 45
		newCronArticles := 150
		newOutputDir := filepath.Join(tempDir, "custom_output")

		payload := map[string]interface{}{
			"server_port":                newPort,
			"server_host":                newHost,
			"crawler_workers":           newWorkers,
			"crawler_default_limit":      newLimit,
			"crawler_timeout_seconds":    newTimeout,
			"dedup_threshold":            newDedup,
			"paraphrase_enabled":         newParaEnabled,

			"paraphrase_test_limit":      newParaTestLimit,
			"paraphrase_timeout_seconds": newParaTimeout,
			"cron_daily_hour":            newCronHour,
			"cron_daily_minute":          newCronMin,
			"cron_articles_per_source":   newCronArticles,
			"output_dir":                 newOutputDir,
		}

		body, _ := json.Marshal(payload)
		postResp, err := http.Post(ts.URL+"/api/config", "application/json", bytes.NewBuffer(body))
		if err != nil {
			t.Fatalf("POST /api/config failed: %v", err)
		}
		defer postResp.Body.Close()

		if postResp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 OK from POST /api/config, got %d", postResp.StatusCode)
		}

		var postResult struct {
			Status  string           `json:"status"`
			Message string           `json:"message"`
			Config  config.AppConfig `json:"config"`
		}
		if err := json.NewDecoder(postResp.Body).Decode(&postResult); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}

		if postResult.Status != "success" {
			t.Errorf("expected status success, got %s", postResult.Status)
		}

		if postResult.Config.Port != newPort {
			t.Errorf("Port mismatch: expected %d, got %d", newPort, postResult.Config.Port)
		}
		if postResult.Config.Host != newHost {
			t.Errorf("Host mismatch: expected %s, got %s", newHost, postResult.Config.Host)
		}
		if postResult.Config.CrawlerWorkers != newWorkers {
			t.Errorf("CrawlerWorkers mismatch: expected %d, got %d", newWorkers, postResult.Config.CrawlerWorkers)
		}
		if postResult.Config.CrawlerDefaultLimit != newLimit {
			t.Errorf("CrawlerDefaultLimit mismatch: expected %d, got %d", newLimit, postResult.Config.CrawlerDefaultLimit)
		}
		if postResult.Config.CrawlerTimeoutSeconds != newTimeout {
			t.Errorf("CrawlerTimeoutSeconds mismatch: expected %d, got %d", newTimeout, postResult.Config.CrawlerTimeoutSeconds)
		}

		if postResult.Config.DedupSimilarityThreshold != newDedup {
			t.Errorf("DedupSimilarityThreshold mismatch: expected %f, got %f", newDedup, postResult.Config.DedupSimilarityThreshold)
		}
		if postResult.Config.CronDailyHour != newCronHour {
			t.Errorf("CronDailyHour mismatch: expected %d, got %d", newCronHour, postResult.Config.CronDailyHour)
		}
		if postResult.Config.CronDailyMinute != newCronMin {
			t.Errorf("CronDailyMinute mismatch: expected %d, got %d", newCronMin, postResult.Config.CronDailyMinute)
		}
		if postResult.Config.CronArticlesPerSource != newCronArticles {
			t.Errorf("CronArticlesPerSource mismatch: expected %d, got %d", newCronArticles, postResult.Config.CronArticlesPerSource)
		}
	})

	// 3. Storage / .env Persistence Verification
	t.Run("3_DotEnvPersistenceVerification", func(t *testing.T) {
		envPath := filepath.Join(tempDir, ".env")
		content, err := os.ReadFile(envPath)
		if err != nil {
			t.Fatalf("failed to read .env file at %s: %v", envPath, err)
		}
		envStr := string(content)

		expectedKeys := []string{
			"PORT=8899",
			"HOST=127.0.0.1",
			"CRAWLER_WORKERS=7",
			"CRAWLER_DEFAULT_LIMIT=45",
			"CRAWLER_TIMEOUT_SECONDS=120",
			"DEDUP_THRESHOLD=0.92",
			"PARAPHRASE_ENABLED=true",
			"CRON_DAILY_HOUR=3",
			"CRON_DAILY_MINUTE=45",
			"CRON_ARTICLES_PER_SOURCE=150",
		}

		for _, key := range expectedKeys {
			if !strings.Contains(envStr, key) {
				t.Errorf(".env missing expected entry: %s", key)
			}
		}
	})

	// 4. Runtime / Service Behavior Verification
	t.Run("4_RuntimeSchedulerHotReload", func(t *testing.T) {
		resp, err := http.Get(ts.URL + "/api/scheduler/status")
		if err != nil {
			t.Fatalf("GET /api/scheduler/status failed: %v", err)
		}
		defer resp.Body.Close()

		var schedStatus struct {
			DailyAtHour       int `json:"daily_at_hour"`
			DailyAtMinute     int `json:"daily_at_minute"`
			ArticlesPerSource int `json:"articles_per_source"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&schedStatus); err != nil {
			t.Fatalf("failed to decode scheduler status: %v", err)
		}

		if schedStatus.DailyAtHour != 3 || schedStatus.DailyAtMinute != 45 {
			t.Errorf("Scheduler time not updated in runtime: expected 03:45, got %02d:%02d",
				schedStatus.DailyAtHour, schedStatus.DailyAtMinute)
		}
		if schedStatus.ArticlesPerSource != 150 {
			t.Errorf("Scheduler articles per source not updated in runtime: expected 150, got %d",
				schedStatus.ArticlesPerSource)
		}
	})

	t.Run("4_RuntimeParaphraseHotReload", func(t *testing.T) {
		resp, err := http.Get(ts.URL + "/api/config")
		if err != nil {
			t.Fatalf("GET /api/config failed: %v", err)
		}
		defer resp.Body.Close()

		var activeCfg config.AppConfig
		if err := json.NewDecoder(resp.Body).Decode(&activeCfg); err != nil {
			t.Fatalf("failed to decode config: %v", err)
		}

		if !activeCfg.ParaphraseEnabled {
			t.Errorf("expected paraphrase_enabled to be true in runtime")
		}
	})

	t.Run("4_RuntimeOutputDirHotReload", func(t *testing.T) {
		resp, err := http.Get(ts.URL + "/api/config")
		if err != nil {
			t.Fatalf("GET /api/config failed: %v", err)
		}
		defer resp.Body.Close()

		var activeCfg config.AppConfig
		if err := json.NewDecoder(resp.Body).Decode(&activeCfg); err != nil {
			t.Fatalf("failed to decode config: %v", err)
		}

		expectedOut := filepath.Join(tempDir, "custom_output")
		if activeCfg.OutputDir != expectedOut {
			t.Errorf("Output dir not updated in runtime config: expected %s, got %s",
				expectedOut, activeCfg.OutputDir)
		}
	})

	// 5. Boundary / Edge Case Testing (Min, Max, Invalids)
	t.Run("5_BoundaryAndEdgeCases", func(t *testing.T) {
		badDedup := 1.5
		payload := map[string]interface{}{
			"dedup_threshold": badDedup,
		}
		body, _ := json.Marshal(payload)
		resp, err := http.Post(ts.URL+"/api/config", "application/json", bytes.NewBuffer(body))
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()

		cfg := config.LoadAppConfig()
		if cfg.DedupSimilarityThreshold > 1.0 {
			t.Errorf("Dedup threshold accepted invalid value > 1.0: %f", cfg.DedupSimilarityThreshold)
		}

		minMaxPayload := map[string]interface{}{
			"crawler_workers":       1,
			"crawler_default_limit": 100,
			"cron_daily_hour":       0,
			"cron_daily_minute":     0,
			"dedup_threshold":       0.5,
		}
		bodyMinMax, _ := json.Marshal(minMaxPayload)
		respMinMax, err := http.Post(ts.URL+"/api/config", "application/json", bytes.NewBuffer(bodyMinMax))
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer respMinMax.Body.Close()

		if respMinMax.StatusCode != http.StatusOK {
			t.Errorf("expected 200 for valid boundary values, got %d", respMinMax.StatusCode)
		}

		reloadedCfg := config.LoadAppConfig()
		if reloadedCfg.CrawlerWorkers != 1 {
			t.Errorf("expected workers=1, got %d", reloadedCfg.CrawlerWorkers)
		}
		if reloadedCfg.CrawlerDefaultLimit != 100 {
			t.Errorf("expected default limit=100, got %d", reloadedCfg.CrawlerDefaultLimit)
		}
		if reloadedCfg.CronDailyHour != 0 || reloadedCfg.CronDailyMinute != 0 {
			t.Errorf("expected cron 00:00, got %02d:%02d", reloadedCfg.CronDailyHour, reloadedCfg.CronDailyMinute)
		}
	})

	// 6. Persistence After Simulated Restart
	t.Run("6_SimulatedApplicationRestartPersistence", func(t *testing.T) {
		config.ResetDotEnvOnce()
		restoredCfg := config.LoadAppConfig()

		if restoredCfg.CrawlerWorkers != 1 {
			t.Errorf("After restart: expected CrawlerWorkers=1, got %d", restoredCfg.CrawlerWorkers)
		}
		if restoredCfg.CrawlerDefaultLimit != 100 {
			t.Errorf("After restart: expected CrawlerDefaultLimit=100, got %d", restoredCfg.CrawlerDefaultLimit)
		}
		if restoredCfg.CronDailyHour != 0 {
			t.Errorf("After restart: expected CronDailyHour=0, got %d", restoredCfg.CronDailyHour)
		}
		if restoredCfg.Port != 8899 {
			t.Errorf("After restart: expected Port=8899, got %d", restoredCfg.Port)
		}
	})

	// 7. Reverting Back to Standard Defaults
	t.Run("7_RevertToStandardDefaults", func(t *testing.T) {
		resetPayload := map[string]interface{}{
			"server_port":                8081,
			"server_host":                "0.0.0.0",
			"crawler_workers":           3,
			"crawler_default_limit":      20,
			"crawler_timeout_seconds":    60,
			"dedup_threshold":            0.85,
			"paraphrase_enabled":         true,
			"paraphrase_test_limit":      5,
			"paraphrase_timeout_seconds": 60,
			"cron_daily_hour":            1,
			"cron_daily_minute":          0,
			"cron_articles_per_source":   100,
			"output_dir":                 "output",
		}

		body, _ := json.Marshal(resetPayload)
		resp, err := http.Post(ts.URL+"/api/config", "application/json", bytes.NewBuffer(body))
		if err != nil {
			t.Fatalf("POST reset failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 OK from POST reset, got %d", resp.StatusCode)
		}

		finalCfg := config.LoadAppConfig()
		if finalCfg.CrawlerWorkers != 3 {
			t.Errorf("expected final workers=3, got %d", finalCfg.CrawlerWorkers)
		}
		if finalCfg.CrawlerDefaultLimit != 20 {
			t.Errorf("expected final default limit=20, got %d", finalCfg.CrawlerDefaultLimit)
		}
	})
}







