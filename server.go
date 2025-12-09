package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io/ioutil"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// CoursePart represents a part of the course (a folder)
type CoursePart struct {
	Title   string
	Lessons []Lesson
}

// Lesson represents a single lesson (an HTML file)
type Lesson struct {
	Title string
	Path  string
}

var courseStructure []CoursePart
var flatLessonList []Lesson

func main() {
	// Command line flags
	enableTunnel := flag.Bool("tunnel", false, "Enable Cloudflare tunnel for public access")
	tunnelType := flag.String("tunnel-type", "cloudflare", "Tunnel type: cloudflare or ngrok (default: cloudflare)")
	port := flag.String("port", "8081", "Server port")
	flag.Parse()

	err := buildCourseStructure(".")
	if err != nil {
		log.Fatalf("Failed to build course structure: %v", err)
	}

	http.HandleFunc("/", tocHandler)
	http.HandleFunc("/lesson/", lessonHandler)

	addr := ":" + *port
	log.Printf("Starting server on %s", addr)

	// Start tunnel if enabled
	if *enableTunnel {
		// Start tunnel based on type
		switch strings.ToLower(*tunnelType) {
		case "cloudflare":
			go startCloudflareTunnel(*port)
		case "ngrok":
			go startNgrokTunnel(*port)
		default:
			log.Printf("⚠️  Unknown tunnel type: %s. Using Cloudflare.", *tunnelType)
			go startCloudflareTunnel(*port)
		}
	}

	log.Fatal(http.ListenAndServe(addr, nil))
}

func buildCourseStructure(root string) error {
	// Let's clear the slices to avoid duplicates on rebuild
	courseStructure = nil
	flatLessonList = nil

	// Map to store course parts by their full path
	partMap := make(map[string]*CoursePart)

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() && strings.HasSuffix(strings.ToLower(info.Name()), ".html") {
			// Ignore the file that will be generated
			if info.Name() == "index.html" {
				return nil
			}

			// Get relative path from root
			relPath, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}

			dir := filepath.Dir(relPath)
			partTitle := dir

			// Use full directory path as key to maintain hierarchy
			if partTitle == "." {
				partTitle = "Корневая папка"
			}

			currentPart, exists := partMap[partTitle]
			if !exists {
				newPart := CoursePart{
					Title:   partTitle,
					Lessons: []Lesson{},
				}
				courseStructure = append(courseStructure, newPart)
				currentPart = &courseStructure[len(courseStructure)-1]
				partMap[partTitle] = currentPart
			}

			lesson := Lesson{
				Title: strings.TrimSuffix(info.Name(), ".html"),
				Path:  filepath.ToSlash(relPath),
			}

			currentPart.Lessons = append(currentPart.Lessons, lesson)
			flatLessonList = append(flatLessonList, lesson)
		}
		return nil
	})

	return err
}

func tocHandler(w http.ResponseWriter, r *http.Request) {
	tmpl, err := template.New("toc").Parse(tocTemplate)
	if err != nil {
		http.Error(w, "Failed to parse template", http.StatusInternalServerError)
		return
	}

	err = tmpl.Execute(w, courseStructure)
	if err != nil {
		http.Error(w, "Failed to execute template", http.StatusInternalServerError)
	}
}

func lessonHandler(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/lesson/")
	// Normalize path separators
	path = filepath.FromSlash(path)

	content, err := ioutil.ReadFile(path)
	if err != nil {
		http.Error(w, "Lesson not found", http.StatusNotFound)
		return
	}

	// Find current lesson index - compare normalized paths
	currentIndex := -1
	normalizedPath := filepath.ToSlash(path)
	for i, lesson := range flatLessonList {
		if lesson.Path == normalizedPath {
			currentIndex = i
			break
		}
	}

	if currentIndex == -1 {
		http.Error(w, "Lesson not found in structure", http.StatusInternalServerError)
		return
	}

	// Basic navigation
	prevLesson := ""
	prevDisabled := ""
	if currentIndex > 0 {
		prevLesson = "/lesson/" + flatLessonList[currentIndex-1].Path
	} else {
		prevDisabled = "disabled"
	}
	nextLesson := ""
	nextDisabled := ""
	if currentIndex < len(flatLessonList)-1 {
		nextLesson = "/lesson/" + flatLessonList[currentIndex+1].Path
	} else {
		nextDisabled = "disabled"
	}

	navHTML := fmt.Sprintf(navigationTemplate, prevLesson, prevDisabled, nextLesson, nextDisabled)

	// Try to inject navigation before </body> tag
	bodyClose := []byte("</body>")
	if bytes.Contains(content, bodyClose) {
		finalHTML := bytes.Replace(content, bodyClose, []byte(navHTML+"</body>"), 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(finalHTML)
	} else {
		// If no </body> tag, append navigation at the end
		finalHTML := append(content, []byte(navHTML)...)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(finalHTML)
	}
}

const tocTemplate = `
<!DOCTYPE html>
<html>
<head>
    <title>Оглавление курса - Go-разработчик</title>
    <meta charset="utf-8">
    <style>
        * { margin: 0; padding: 0; box-sizing: border-box; }
        body { 
            font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;
            line-height: 1.6;
            color: #333;
            background: #f5f5f5;
            padding: 20px;
        }
        .container {
            max-width: 1200px;
            margin: 0 auto;
            background: white;
            padding: 40px;
            border-radius: 8px;
            box-shadow: 0 2px 10px rgba(0,0,0,0.1);
        }
        h1 {
            color: #2c3e50;
            margin-bottom: 30px;
            padding-bottom: 15px;
            border-bottom: 3px solid #3498db;
            font-size: 2.5em;
        }
        .course-part {
            margin-bottom: 40px;
        }
        h2 {
            color: #34495e;
            border-bottom: 2px solid #ecf0f1;
            padding-bottom: 10px;
            margin-bottom: 15px;
            font-size: 1.5em;
        }
        ul {
            list-style-type: none;
            padding-left: 0;
        }
        li {
            margin-bottom: 8px;
        }
        li a {
            display: block;
            padding: 12px 15px;
            text-decoration: none;
            color: #34495e;
            background: #f8f9fa;
            border-left: 4px solid #3498db;
            border-radius: 4px;
            transition: all 0.3s ease;
        }
        li a:hover {
            background: #e8f4f8;
            border-left-color: #2980b9;
            transform: translateX(5px);
            color: #2980b9;
        }
        .lesson-counter {
            color: #7f8c8d;
            font-size: 0.9em;
            margin-top: 5px;
        }
    </style>
</head>
<body>
    <div class="container">
        <h1>📚 Оглавление курса</h1>
        {{range .}}
        <div class="course-part">
            <h2>{{.Title}}</h2>
            <ul>
                {{range .Lessons}}
                <li>
                    <a href="/lesson/{{.Path}}">{{.Title}}</a>
                </li>
                {{end}}
            </ul>
            <div class="lesson-counter">Уроков в разделе: {{len .Lessons}}</div>
        </div>
        {{end}}
    </div>
</body>
</html>
`

// NgrokTunnel represents the tunnel information from ngrok API
type NgrokTunnel struct {
	PublicURL string `json:"public_url"`
	Config    struct {
		Addr string `json:"addr"`
	} `json:"config"`
}

// NgrokAPIResponse represents the response from ngrok API
type NgrokAPIResponse struct {
	Tunnels []NgrokTunnel `json:"tunnels"`
}

// startNgrokTunnel starts an ngrok tunnel using Docker and displays the public URL
func startNgrokTunnel(port string) {
	// Wait a bit for the server to start
	time.Sleep(2 * time.Second)

	// Check if Docker is available
	dockerCmd := "docker"
	if runtime.GOOS == "windows" {
		dockerCmd = "docker.exe"
	}

	// Check if Docker exists
	_, err := exec.LookPath(dockerCmd)
	if err != nil {
		log.Printf("⚠️  Docker not found in PATH. Please install Docker from https://www.docker.com/get-started")
		log.Printf("   Or run without -tunnel flag to use local server only")
		return
	}

	// Check if Docker is running
	checkCmd := exec.Command(dockerCmd, "ps")
	if err := checkCmd.Run(); err != nil {
		log.Printf("⚠️  Docker is not running. Please start Docker Desktop")
		log.Printf("   Or run without -tunnel flag to use local server only")
		return
	}

	log.Println("🌐 Starting ngrok tunnel via Docker...")
	log.Println("   This will create a public URL accessible from anywhere")

	// Determine host address for ngrok to connect to
	hostAddr := "host.docker.internal"
	if runtime.GOOS == "linux" {
		// On Linux, use host network or gateway IP
		hostAddr = "172.17.0.1" // Default Docker bridge gateway
	}

	// Stop any existing ngrok container
	stopCmd := exec.Command(dockerCmd, "stop", "ngrok-tunnel")
	stopCmd.Run()
	exec.Command(dockerCmd, "rm", "ngrok-tunnel").Run()

	// Start ngrok container
	// Using ngrok/ngrok:latest image
	cmd := exec.Command(dockerCmd, "run", "--rm", "-d",
		"--name", "ngrok-tunnel",
		"-p", "4040:4040",
		"ngrok/ngrok:latest",
		"http", fmt.Sprintf("%s:%s", hostAddr, port))

	// Capture output
	stdout, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("❌ Failed to start ngrok container: %v", err)
		log.Printf("   Output: %s", string(stdout))
		log.Printf("   Make sure Docker is running and you have internet connection")
		return
	}

	log.Printf("   Container started: %s", strings.TrimSpace(string(stdout)))

	// Wait a bit for ngrok to start
	time.Sleep(4 * time.Second)

	// Try to get public URL from ngrok API
	publicURL := getNgrokPublicURL()
	if publicURL != "" {
		log.Printf("✅ Ngrok tunnel is ready!")
		log.Printf("🌍 Public URL: %s", publicURL)
		log.Printf("   Share this URL to access the course from any device")
		log.Printf("   Local URL: http://localhost:%s", port)
		log.Printf("   Ngrok Dashboard: http://localhost:4040")
	} else {
		log.Printf("⚠️  Could not retrieve public URL from ngrok API")
		log.Printf("   Check ngrok dashboard at http://localhost:4040")
		log.Printf("   Container logs: docker logs ngrok-tunnel")
	}

	// Monitor container status in background
	go func() {
		for {
			time.Sleep(10 * time.Second)
			checkCmd := exec.Command(dockerCmd, "ps", "--filter", "name=ngrok-tunnel", "--format", "{{.Status}}")
			output, err := checkCmd.Output()
			if err != nil || strings.TrimSpace(string(output)) == "" {
				log.Printf("⚠️  Ngrok container stopped")
				return
			}
		}
	}()
}

// getNgrokPublicURL retrieves the public URL from ngrok's local API
func getNgrokPublicURL() string {
	// Ngrok exposes a local API on port 4040 (mapped from Docker container)
	apiURL := "http://127.0.0.1:4040/api/tunnels"

	// Try multiple times as ngrok might need a moment to start
	for i := 0; i < 5; i++ {
		resp, err := http.Get(apiURL)
		if err != nil {
			time.Sleep(1 * time.Second)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			time.Sleep(1 * time.Second)
			continue
		}

		body, err := ioutil.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			time.Sleep(1 * time.Second)
			continue
		}

		var apiResp NgrokAPIResponse
		if err := json.Unmarshal(body, &apiResp); err != nil {
			time.Sleep(1 * time.Second)
			continue
		}

		// Find the first https tunnel (prefer https over http)
		for _, tunnel := range apiResp.Tunnels {
			if strings.HasPrefix(tunnel.PublicURL, "https://") {
				return tunnel.PublicURL
			}
		}

		// If no https, return the first tunnel
		if len(apiResp.Tunnels) > 0 {
			return apiResp.Tunnels[0].PublicURL
		}

		time.Sleep(1 * time.Second)
	}

	return ""
}

// startCloudflareTunnel starts a Cloudflare tunnel using Docker
// Returns true if successful, false otherwise
func startCloudflareTunnel(port string) bool {
	// Wait a bit for the server to start
	time.Sleep(2 * time.Second)

	// Check if Docker is available
	dockerCmd := "docker"
	if runtime.GOOS == "windows" {
		dockerCmd = "docker.exe"
	}

	// Check if Docker exists
	_, err := exec.LookPath(dockerCmd)
	if err != nil {
		log.Printf("⚠️  Docker not found in PATH")
		log.Printf("   Install Docker from: https://www.docker.com/get-started")
		log.Printf("   Or use -tunnel-type ngrok for alternative tunnel")
		return false
	}

	// Check if Docker is running
	checkCmd := exec.Command(dockerCmd, "ps")
	if err := checkCmd.Run(); err != nil {
		log.Printf("⚠️  Docker is not running. Please start Docker Desktop")
		log.Printf("   Or run without -tunnel flag to use local server only")
		return false
	}

	log.Println("🌐 Starting Cloudflare tunnel via Docker...")
	log.Println("   This will create a stable public URL accessible from anywhere")

	// Determine host address for cloudflared to connect to
	hostAddr := "host.docker.internal"
	if runtime.GOOS == "linux" {
		// On Linux, use host network or gateway IP
		hostAddr = "172.17.0.1" // Default Docker bridge gateway
	}

	// Stop any existing cloudflared container
	stopCmd := exec.Command(dockerCmd, "stop", "cloudflared-tunnel")
	stopCmd.Run()
	exec.Command(dockerCmd, "rm", "cloudflared-tunnel").Run()

	// Build Docker command arguments
	args := []string{"run", "--rm", "-d", "--name", "cloudflared-tunnel"}

	args = append(args, "cloudflare/cloudflared:latest",
		"tunnel", "--url", fmt.Sprintf("http://%s:%s", hostAddr, port))

	// Start cloudflared container
	// Using cloudflare/cloudflared:latest image
	cmd := exec.Command(dockerCmd, args...)

	// Capture output
	stdout, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("❌ Failed to start Cloudflare tunnel container: %v", err)
		log.Printf("   Output: %s", string(stdout))
		log.Printf("   Make sure Docker is running and you have internet connection")
		return false
	}

	log.Printf("   Container started: %s", strings.TrimSpace(string(stdout)))
	log.Println("   Cloudflare tunnel process started, waiting for URL...")

	// Channel to signal when URL is found
	urlFound := make(chan string, 1)

	// Monitor container logs to extract URL
	go func() {
		// Wait a bit for container to start
		time.Sleep(2 * time.Second)

		// Get logs from container
		logsCmd := exec.Command(dockerCmd, "logs", "-f", "cloudflared-tunnel")
		stdoutPipe, err := logsCmd.StdoutPipe()
		if err != nil {
			return
		}

		stderrPipe, err := logsCmd.StderrPipe()
		if err != nil {
			return
		}

		if err := logsCmd.Start(); err != nil {
			return
		}

		// Read stdout
		go func() {
			scanner := bufio.NewScanner(stdoutPipe)
			for scanner.Scan() {
				line := scanner.Text()
				// Cloudflare outputs URL in format: "https://xxxxx.trycloudflare.com"
				if strings.Contains(line, "https://") && strings.Contains(line, "trycloudflare.com") {
					url := extractCloudflareURLFromLine(line)
					if url != "" {
						select {
						case urlFound <- url:
						default:
						}
					}
				}
			}
		}()

		// Read stderr
		go func() {
			scanner := bufio.NewScanner(stderrPipe)
			for scanner.Scan() {
				line := scanner.Text()
				if strings.Contains(line, "https://") && strings.Contains(line, "trycloudflare.com") {
					url := extractCloudflareURLFromLine(line)
					if url != "" {
						select {
						case urlFound <- url:
						default:
						}
					}
				}
			}
		}()

		logsCmd.Wait()
	}()

	// Also try to get URL from recent logs (in case we missed it)
	go func() {
		time.Sleep(3 * time.Second)
		for i := 0; i < 10; i++ {
			logsCmd := exec.Command(dockerCmd, "logs", "cloudflared-tunnel")
			output, err := logsCmd.CombinedOutput()
			if err == nil {
				lines := strings.Split(string(output), "\n")
				for _, line := range lines {
					if strings.Contains(line, "https://") && strings.Contains(line, "trycloudflare.com") {
						url := extractCloudflareURLFromLine(line)
						if url != "" {
							select {
							case urlFound <- url:
							default:
							}
							return
						}
					}
				}
			}
			time.Sleep(1 * time.Second)
		}
	}()

	// Wait for URL to be found (with timeout)
	select {
	case url := <-urlFound:
		log.Printf("✅ Cloudflare tunnel is ready!")
		log.Printf("🌍 Public URL: %s", url)
		log.Printf("   Share this URL to access the course from any device")
		log.Printf("   Local URL: http://localhost:%s", port)
		log.Printf("   Press Ctrl+C to stop the tunnel")
		log.Printf("   Container logs: docker logs cloudflared-tunnel")
		return true
	case <-time.After(30 * time.Second):
		log.Printf("⚠️  Timeout waiting for Cloudflare tunnel URL")
		log.Printf("   Check container logs: docker logs cloudflared-tunnel")
		log.Printf("   The tunnel might still be starting, check logs for URL")
		return false
	}
}

// extractCloudflareURLFromLine extracts URL from Cloudflare output line
func extractCloudflareURLFromLine(line string) string {
	// Look for https:// pattern
	start := strings.Index(line, "https://")
	if start == -1 {
		return ""
	}

	// Find the end of URL (space, newline, or end of string)
	end := start + 8 // "https://" length
	for end < len(line) {
		if line[end] == ' ' || line[end] == '\n' || line[end] == '\r' || line[end] == '\t' || line[end] == '"' {
			break
		}
		end++
	}

	url := line[start:end]
	// Remove trailing punctuation if any
	url = strings.TrimRight(url, ".,;:!?)")

	// Verify it's a Cloudflare URL
	if strings.Contains(url, "trycloudflare.com") {
		return url
	}

	return ""
}

const navigationTemplate = `
<style>
    .course-navigation {
        position: fixed;
        bottom: 0;
        left: 0;
        right: 0;
        background: linear-gradient(135deg, #667eea 0%%, #764ba2 100%%);
        padding: 20px;
        box-shadow: 0 -2px 10px rgba(0,0,0,0.2);
        z-index: 1000;
        display: flex;
        justify-content: center;
        gap: 15px;
        flex-wrap: wrap;
    }
    .nav-button {
        padding: 12px 30px;
        font-size: 16px;
        font-weight: 600;
        border: none;
        border-radius: 25px;
        cursor: pointer;
        transition: all 0.3s ease;
        text-decoration: none;
        display: inline-block;
        color: white;
        background: rgba(255, 255, 255, 0.2);
        backdrop-filter: blur(10px);
        border: 2px solid rgba(255, 255, 255, 0.3);
    }
    .nav-button:hover:not(.disabled) {
        background: rgba(255, 255, 255, 0.3);
        transform: translateY(-2px);
        box-shadow: 0 4px 12px rgba(0,0,0,0.3);
    }
    .nav-button.disabled {
        opacity: 0.5;
        cursor: not-allowed;
        pointer-events: none;
    }
    .nav-button.home {
        background: rgba(255, 255, 255, 0.25);
    }
    body {
        padding-bottom: 100px;
    }
</style>
<div class="course-navigation">
    <a href="%s" class="nav-button %s">◀ Назад</a>
    <a href="/" class="nav-button home">🏠 На главную</a>
    <a href="%s" class="nav-button %s">Вперёд ▶</a>
</div>
`
