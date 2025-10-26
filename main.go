package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/montanaflynn/stats"
	"gonum.org/v1/gonum/stat/distuv"
)

type Scoreboard struct {
	Events []Event `json:"events"`
}
type Event struct {
	ID           string        `json:"id"`
	Date         string        `json:"date"`
	Competitions []Competition `json:"competitions"`
	Status       *EventStatus  `json:"status,omitempty"`
}
type EventStatus struct {
	Type StatusType `json:"type"`
}
type StatusType struct {
	State string `json:"state"`
}

type Competition struct {
	Competitors []Competitor `json:"competitors"`
	Status      *EventStatus `json:"status,omitempty"`
}
type Competitor struct {
	HomeAway string `json:"homeAway"`
	Score    string `json:"score"`
	Team     Team   `json:"team"`
}
type Team struct {
	ID           string `json:"id"`
	DisplayName  string `json:"displayName"`
	Abbreviation string `json:"abbreviation"`
}

func fetchScoresByDate(date string) (*Scoreboard, error) {
	url := fmt.Sprintf("https://site.api.espn.com/apis/site/v2/sports/basketball/nba/scoreboard?dates=%s", date)
	resp, err := http.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", date, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("scoreboard %s: status %d", date, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var sb Scoreboard
	if err := json.Unmarshal(body, &sb); err != nil {
		return nil, fmt.Errorf("json parse %s: %w", date, err)
	}
	return &sb, nil
}

func getPoints(points []float64, team string) ([]float64, error) {
	date := time.Now().AddDate(0, 0, -1)

	for len(points) < 5 {
		ds := date.Format("20060102")
		fmt.Printf("Fetching %s...\n", ds)
		sb, err := fetchScoresByDate(ds)
		if err != nil {
			fmt.Println("  skip:", err)
			date = date.AddDate(0, 0, -1)
			time.Sleep(120 * time.Millisecond)
			continue
		}

		for _, ev := range sb.Events {
			for _, comp := range ev.Competitions {
				state := ""
				if comp.Status != nil {
					state = comp.Status.Type.State
				} else if ev.Status != nil {
					state = ev.Status.Type.State
				}
				if strings.ToLower(state) != "post" {
					continue
				}

				for _, c := range comp.Competitors {
					if strings.EqualFold(c.Team.DisplayName, team) || strings.EqualFold(c.Team.Abbreviation, team) {
						pts, err := strconv.ParseFloat(c.Score, 64)
						if err != nil {
							fmt.Printf("  warn: bad score %q\n", c.Score)
							continue
						}
						points = append(points, pts)
						fmt.Printf("  -> %s: %.0f (collected %d/%d)\n", c.Team.DisplayName, pts, len(points), 5)
					}

				}
				if len(points) >= 5 {
					break
				}
			}
			if len(points) >= 5 {
				break
			}
		}

		date = date.AddDate(0, 0, -1)
		time.Sleep(120 * time.Millisecond)
	}

	return points, nil
}

func winProb(teamAPts, teamBPts []float64, diff float64) (float64, error) {
	stdDevA, err := stats.StandardDeviation(teamAPts)
	if err != nil {
		return 0, err
	}
	stdDevB, err := stats.StandardDeviation(teamBPts)
	if err != nil {
		return 0, err
	}

	sigma := (stdDevA + stdDevB) / 2.0
	if sigma == 0 {
		sigma = 12
	}

	norm := distuv.Normal{Mu: 0, Sigma: sigma}
	return 1 - norm.CDF(-diff), nil
}

func main() {
	in := bufio.NewReader(os.Stdin)

	fmt.Print("Enter Team A (name or abbr, e.g., Boston Celtics or BOS): ")
	rawA, _ := in.ReadString('\n')
	teamA := strings.TrimSpace(rawA)
	if teamA == "" {
		fmt.Println("Team cannot be empty.")
		return
	}

	fmt.Print("Enter Team B (name or abbr, e.g., Toronto Raptors or TOR): ")
	rawB, _ := in.ReadString('\n')
	teamB := strings.TrimSpace(rawB)
	if teamB == "" {
		fmt.Println("Team cannot be empty.")
		return
	}

	pointsA, err := getPoints(make([]float64, 0, 5), teamA)
	if err != nil {
		fmt.Println("Team A error:", err)
		return
	}
	pointsB, err := getPoints(make([]float64, 0, 5), teamB)
	if err != nil {
		fmt.Println("Team B error:", err)
		return
	}

	fmt.Printf("\nLast %d games for %s (newest→oldest by collection day): %v\n", 5, teamA, pointsA)
	fmt.Printf("Last %d games for %s (newest→oldest by collection day): %v\n", 5, teamB, pointsB)

	meanA, _ := stats.Mean(pointsA)
	stdDevA, _ := stats.StandardDeviation(pointsA)
	medianA, _ := stats.Median(pointsA)

	meanB, _ := stats.Mean(pointsB)
	stdDevB, _ := stats.StandardDeviation(pointsB)
	medianB, _ := stats.Median(pointsB)

	fmt.Printf("\n%s — Mean: %.2f  StdDev: %.2f  Median: %.2f\n", teamA, meanA, stdDevA, medianA)
	fmt.Printf("%s — Mean: %.2f  StdDev: %.2f  Median: %.2f\n", teamB, meanB, stdDevB, medianB)

	expectedDiff := (meanA - meanB) - 3.0

	prob, err := winProb(pointsA, pointsB, expectedDiff)
	if err != nil {
		fmt.Println("\nWin prob error:", err)
	}

	fmt.Printf("\nWin prob for %s: %.2f%%\n", teamA, prob*100)
}
