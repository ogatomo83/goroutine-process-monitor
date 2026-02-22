(function () {
    "use strict";

    // --- State ---
    let latestSnapshot = null;
    let ws = null;
    let reconnectTimer = null;
    let errorHistory = []; // accumulated errors
    var maxErrorHistory = 500;

    // --- Color map for goroutine states ---
    const stateColors = {
        "running":       "#52b788",
        "chan receive":   "#ffd166",
        "chan send":      "#ffd166",
        "select":        "#a8dadc",
        "IO wait":       "#83c5be",
        "sleep":         "#83c5be",
        "syscall":       "#f4845f",
        "semacquire":    "#c77dff",
        "preempted":     "#ff6b6b",
        "idle":          "#666",
    };

    function stateColor(state) {
        for (const [key, color] of Object.entries(stateColors)) {
            if (state.toLowerCase().includes(key.toLowerCase())) return color;
        }
        return "#888";
    }

    function stateCSSClass(state) {
        const s = state.toLowerCase();
        if (s === "running") return "state-running";
        if (s.includes("chan")) return "state-chan";
        if (s.includes("io") || s.includes("sleep")) return "state-io";
        if (s.includes("syscall")) return "state-syscall";
        if (s.includes("select")) return "state-select";
        if (s.includes("semacquire")) return "state-semacquire";
        return "";
    }

    // --- WebSocket ---
    function connect() {
        const protocol = location.protocol === "https:" ? "wss:" : "ws:";
        const url = protocol + "//" + location.host + "/ws";
        ws = new WebSocket(url);

        ws.onopen = function () {
            setStatus(true);
            if (reconnectTimer) {
                clearTimeout(reconnectTimer);
                reconnectTimer = null;
            }
        };

        ws.onmessage = function (evt) {
            try {
                const snap = JSON.parse(evt.data);
                latestSnapshot = snap;
                render(snap);
            } catch (e) {
                console.error("parse error:", e);
            }
        };

        ws.onclose = function () {
            setStatus(false);
            scheduleReconnect();
        };

        ws.onerror = function () {
            ws.close();
        };
    }

    function scheduleReconnect() {
        if (!reconnectTimer) {
            reconnectTimer = setTimeout(function () {
                reconnectTimer = null;
                connect();
            }, 3000);
        }
    }

    function setStatus(connected) {
        const el = document.getElementById("status");
        if (connected) {
            el.className = "status connected";
            el.textContent = "Connected";
        } else {
            el.className = "status disconnected";
            el.textContent = "Disconnected";
        }
    }

    // --- Rendering ---
    function render(snap) {
        // Error bar
        const errBar = document.getElementById("error-bar");
        if (snap.error) {
            errBar.textContent = "Error: " + snap.error;
            errBar.classList.remove("hidden");
        } else {
            errBar.classList.add("hidden");
        }

        // Header PID
        document.getElementById("pid-display").textContent = "PID: " + snap.targetPid;

        // Process stats
        const p = snap.process || {};
        document.getElementById("stat-pid").textContent = p.pid || "-";
        document.getElementById("stat-threads").textContent = (snap.osThreads || []).length || p.threadCount || "-";
        document.getElementById("stat-rss").textContent = formatBytes(p.rss || 0);
        document.getElementById("stat-cpu").textContent = (p.cpuPercent || 0).toFixed(1) + "%";
        document.getElementById("stat-mem").textContent = (p.memPercent || 0).toFixed(1) + "%";
        var goroutines = snap.goroutines || [];
        document.getElementById("stat-goroutines").textContent = goroutines.length;

        var active = 0;
        var waiting = 0;
        for (var gi = 0; gi < goroutines.length; gi++) {
            var s = goroutines[gi].state.toLowerCase();
            if (s === "running" || s === "runnable") {
                active++;
            } else {
                waiting++;
            }
        }
        document.getElementById("stat-active").textContent = active;
        document.getElementById("stat-waiting").textContent = waiting;

        document.getElementById("stat-command").textContent = truncate(p.command || "-", 40);

        // OS Threads table
        renderThreadsTable(snap.osThreads || []);

        // Goroutine summary
        renderGoroutineSummary(snap.goroutines || []);

        // Goroutines table
        renderGoroutinesTable(snap.goroutines || []);

        // App errors
        if (snap.appErrors && snap.appErrors.length > 0) {
            errorHistory = errorHistory.concat(snap.appErrors);
            if (errorHistory.length > maxErrorHistory) {
                errorHistory = errorHistory.slice(errorHistory.length - maxErrorHistory);
            }
            renderErrorLog(snap.appErrors.length);
        }
    }

    function renderThreadsTable(threads) {
        const tbody = document.querySelector("#threads-table tbody");
        tbody.innerHTML = "";
        for (const t of threads) {
            const tr = document.createElement("tr");
            const stateClass = t.state === "R" ? "thread-running" : "thread-sleeping";
            tr.innerHTML =
                "<td>" + t.threadIndex + "</td>" +
                '<td class="' + stateClass + '">' + escapeHtml(t.stateFull) + "</td>" +
                "<td>" + t.cpuPercent.toFixed(1) + "</td>" +
                "<td>" + escapeHtml(t.priority) + "</td>" +
                "<td>" + escapeHtml(t.userTime) + "</td>" +
                "<td>" + escapeHtml(t.systemTime) + "</td>";
            tbody.appendChild(tr);
        }
    }

    function renderGoroutineSummary(goroutines) {
        const counts = {};
        for (const g of goroutines) {
            const s = g.state;
            counts[s] = (counts[s] || 0) + 1;
        }

        const total = goroutines.length || 1;
        const sorted = Object.entries(counts).sort(function (a, b) { return b[1] - a[1]; });

        const container = document.getElementById("goroutine-summary");
        container.innerHTML = "";

        for (const [state, count] of sorted) {
            const row = document.createElement("div");
            row.className = "summary-row";

            const pct = (count / total) * 100;
            const color = stateColor(state);

            row.innerHTML =
                '<span class="summary-count">' + count + '</span>' +
                '<span class="summary-label">' + escapeHtml(state) + '</span>' +
                '<span class="summary-bar" style="width:' + Math.max(pct, 2) + '%;background:' + color + '"></span>';

            container.appendChild(row);
        }
    }

    function renderGoroutinesTable(goroutines) {
        const filter = document.getElementById("goroutine-filter").value.toLowerCase();
        const sortBy = document.getElementById("goroutine-sort").value;

        let filtered = goroutines;
        if (filter) {
            filtered = goroutines.filter(function (g) {
                return g.state.toLowerCase().includes(filter) ||
                    (g.topFunction || "").toLowerCase().includes(filter) ||
                    (g.createdBy || "").toLowerCase().includes(filter) ||
                    String(g.id).includes(filter);
            });
        }

        filtered = filtered.slice().sort(function (a, b) {
            if (sortBy === "state") return a.state.localeCompare(b.state);
            if (sortBy === "wait") return (b.waitMinutes || 0) - (a.waitMinutes || 0);
            return a.id - b.id;
        });

        const tbody = document.querySelector("#goroutines-table tbody");
        tbody.innerHTML = "";

        for (const g of filtered) {
            const tr = document.createElement("tr");
            tr.className = "clickable";
            if (g.lockedToThread) tr.classList.add("locked-border");

            const stateClass = stateCSSClass(g.state);
            const waitStr = g.waitMinutes > 0 ? g.waitMinutes + " min" : "-";

            tr.innerHTML =
                "<td>" + g.id + "</td>" +
                '<td class="' + stateClass + '">' + escapeHtml(g.state) + "</td>" +
                "<td>" + waitStr + "</td>" +
                "<td>" + (g.lockedToThread ? "Yes" : "No") + "</td>" +
                "<td>" + escapeHtml(shortFunc(g.topFunction || "-")) + "</td>" +
                "<td>" + escapeHtml(shortFunc(g.createdBy || "-")) + "</td>";

            tr.addEventListener("click", function () {
                showStack(g);
            });

            tbody.appendChild(tr);
        }
    }

    // --- Stack modal ---
    function showStack(g) {
        const modal = document.getElementById("stack-modal");
        document.getElementById("modal-gid").textContent = g.id;

        let text = "goroutine " + g.id + " [" + g.state + "]:\n";
        if (g.stackFrames) {
            for (const f of g.stackFrames) {
                text += f.function + "(...)\n";
                text += "\t" + f.file + ":" + f.line + "\n";
            }
        }
        if (g.createdBy) {
            text += "created by " + g.createdBy + "\n";
        }

        document.getElementById("modal-stack").textContent = text;
        modal.classList.remove("hidden");
    }

    document.getElementById("modal-close").addEventListener("click", function () {
        document.getElementById("stack-modal").classList.add("hidden");
    });

    document.getElementById("stack-modal").addEventListener("click", function (e) {
        if (e.target === this) {
            this.classList.add("hidden");
        }
    });

    // --- Error log ---
    function renderErrorLog(newCount) {
        document.getElementById("error-count").textContent = errorHistory.length + " errors";

        var tbody = document.querySelector("#errors-table tbody");
        tbody.innerHTML = "";

        // Show newest first
        for (var i = errorHistory.length - 1; i >= 0; i--) {
            var e = errorHistory[i];
            var tr = document.createElement("tr");
            var isNew = i >= errorHistory.length - newCount;
            if (isNew) tr.className = "error-row-new";

            var levelClass = e.level === "error" ? "level-error" : "level-warn";
            var timeStr = new Date(e.timestamp).toLocaleTimeString();

            tr.innerHTML =
                "<td>" + timeStr + "</td>" +
                '<td class="' + levelClass + '">' + escapeHtml(e.level) + "</td>" +
                "<td>" + e.goroutineId + "</td>" +
                "<td>" + escapeHtml(e.function || "-") + "</td>" +
                "<td>" + escapeHtml(e.message) + "</td>";

            tbody.appendChild(tr);
        }
    }

    document.getElementById("error-clear").addEventListener("click", function () {
        errorHistory = [];
        renderErrorLog(0);
    });

    // Re-render on filter/sort change
    document.getElementById("goroutine-filter").addEventListener("input", function () {
        if (latestSnapshot) renderGoroutinesTable(latestSnapshot.goroutines || []);
    });
    document.getElementById("goroutine-sort").addEventListener("change", function () {
        if (latestSnapshot) renderGoroutinesTable(latestSnapshot.goroutines || []);
    });

    // --- Helpers ---
    function formatBytes(bytes) {
        if (bytes === 0) return "0 B";
        var units = ["B", "KB", "MB", "GB"];
        var i = 0;
        var val = bytes;
        while (val >= 1024 && i < units.length - 1) {
            val /= 1024;
            i++;
        }
        return val.toFixed(1) + " " + units[i];
    }

    function truncate(str, maxLen) {
        if (str.length <= maxLen) return str;
        return str.substring(0, maxLen) + "...";
    }

    function shortFunc(name) {
        // Show just the last part: "net/http.(*Server).Serve" -> "(*Server).Serve"
        // But keep package for short names
        if (name.length > 40) {
            var parts = name.split("/");
            return parts[parts.length - 1];
        }
        return name;
    }

    function escapeHtml(str) {
        var div = document.createElement("div");
        div.appendChild(document.createTextNode(str));
        return div.innerHTML;
    }

    // --- Init ---
    connect();
})();
