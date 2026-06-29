package cmd

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/krishnakanthdev5/flakehunter/internal/score"
	"github.com/krishnakanthdev5/flakehunter/internal/store"
	"github.com/krishnakanthdev5/flakehunter/web"
)

var servePort int

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the web dashboard",
	RunE:  runServe,
}

func init() {
	serveCmd.Flags().IntVar(&servePort, "port", 8080, "HTTP port")
	rootCmd.AddCommand(serveCmd)
}

func runServe(cmd *cobra.Command, args []string) error {
	s, err := store.New(dbPath, nil)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer s.Close()

	sub, err := fs.Sub(web.Static, "static")
	if err != nil {
		return fmt.Errorf("embed sub: %w", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(sub)))
	mux.HandleFunc("/api/scores", func(w http.ResponseWriter, r *http.Request) {
		days := queryIntParam(r, "days", 30)
		results, err := score.Run(s.DB(), days, time.Now().UTC())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSONResponse(w, results)
	})
	mux.HandleFunc("/api/trend", func(w http.ResponseWriter, r *http.Request) {
		days := queryIntParam(r, "days", 30)
		cutoff := time.Now().UTC().AddDate(0, 0, -days)
		trend, err := s.TrendData(cutoff)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSONResponse(w, trend)
	})
	mux.HandleFunc("/api/history", func(w http.ResponseWriter, r *http.Request) {
		testName := r.URL.Query().Get("test")
		if testName == "" {
			http.Error(w, "missing 'test' parameter", http.StatusBadRequest)
			return
		}
		days := queryIntParam(r, "days", 30)
		cutoff := time.Now().UTC().AddDate(0, 0, -days)
		history, err := s.TestHistory(testName, cutoff)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSONResponse(w, history)
	})

	addr := fmt.Sprintf(":%d", servePort)
	fmt.Printf("FlakeHunter dashboard → http://localhost%s\n", addr)
	return http.ListenAndServe(addr, mux)
}

func writeJSONResponse(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func queryIntParam(r *http.Request, key string, def int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return def
	}
	return n
}
