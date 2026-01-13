package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const fileName = "notes.json"

// --- States ---
type sessionState int

const (
	stateBrowsing sessionState = iota
	stateEditing
	stateRenaming
)

type Note struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	LastSaved time.Time `json:"last_saved"`
}

// Required for the bubbles/list component
func (n Note) FilterValue() string { return n.Title }
func (n Note) TitleString() string { return n.Title }
func (n Note) Description() string { return n.LastSaved.Format("15:04:05") }

// --- Styles ---
var (
	appStyle     = lipgloss.NewStyle().Margin(1, 2)
	sidebarStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder(), true, false, true, true).Padding(0, 1)
	editorStyle  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder(), true, true, true, false).Padding(0, 1)
	
	activeColor   = lipgloss.Color("205") // Pink
	inactiveColor = lipgloss.Color("240") // Grey
	
	statusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).MarginTop(1)
)

type tickMsg time.Time

type Model struct {
	state      sessionState
	notes      []Note
	list       list.Model
	textarea   textarea.Model
	textinput  textinput.Model
	undoStack  []string
	redoStack  []string
	currentIdx int
	width      int
	height     int
}

// --- Persistence Logic ---
func saveNotes(notes []Note) {
	data, _ := json.MarshalIndent(notes, "", "  ")
	_ = os.WriteFile(fileName, data, 0644)
}

func loadNotes() []Note {
	data, err := os.ReadFile(fileName)
	if err != nil {
		// Default notes if file doesn't exist
		return []Note{
			{ID: "1", Title: "Quick Start", Content: "Press Arrow Keys to browse.\nEnter to Edit.\nCtrl+N for New.", LastSaved: time.Now()},
			{ID: "2", Title: "Example Note", Content: "This is a second note!", LastSaved: time.Now()},
		}
	}
	var notes []Note
	json.Unmarshal(data, &notes)
	return notes
}

func initialModel() Model {
	notes := loadNotes()
	items := make([]list.Item, len(notes))
	for i, n := range notes {
		items[i] = n
	}

	// Sidebar List Setup
	l := list.New(items, list.NewDefaultDelegate(), 30, 0)
	l.Title = "All Notes"
	l.SetShowHelp(false)

	// Editor Setup
	ta := textarea.New()
	ta.Placeholder = "Empty note content..."
	if len(notes) > 0 {
		ta.SetValue(notes[0].Content)
	}
	ta.Blur()

	ti := textinput.New()

	return Model{
		state:     stateBrowsing,
		notes:     notes,
		list:      l,
		textarea:  ta,
		textinput: ti,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(tea.EnterAltScreen, tickCmd())
}

func tickCmd() tea.Cmd {
	return tea.Tick(30*time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		sw := 30
		ew := m.width - sw - 8
		m.list.SetSize(sw, m.height-6)
		m.textarea.SetWidth(ew)
		m.textarea.SetHeight(m.height - 6)

	case tickMsg:
		saveNotes(m.notes)
		return m, tickCmd()

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			saveNotes(m.notes)
			return m, tea.Quit
		}

		// Create New Note Global Shortcut
		if m.state == stateBrowsing && msg.String() == "ctrl+n" {
			newNote := Note{ID: fmt.Sprintf("%d", time.Now().Unix()), Title: "New Note", LastSaved: time.Now()}
			m.notes = append(m.notes, newNote)
			m.list.InsertItem(len(m.notes)-1, newNote)
			m.list.Select(len(m.notes) - 1)
			m.currentIdx = m.list.Index()
			m.textarea.SetValue("")
			m.state = stateRenaming
			m.textinput.SetValue("New Note")
			return m, m.textinput.Focus()
		}
	}

	switch m.state {
	case stateBrowsing:
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "enter":
				m.state = stateEditing
				m.undoStack = []string{} 
				m.redoStack = []string{}
				return m, m.textarea.Focus()
			case "r":
				m.state = stateRenaming
				m.textinput.SetValue(m.notes[m.currentIdx].Title)
				return m, m.textinput.Focus()
			case "x":
				if len(m.notes) > 1 {
					m.notes = append(m.notes[:m.currentIdx], m.notes[m.currentIdx+1:]...)
					m.list.RemoveItem(m.currentIdx)
					m.currentIdx = m.list.Index()
					m.textarea.SetValue(m.notes[m.currentIdx].Content)
					saveNotes(m.notes)
				}
				return m, nil
			}
		}
		
		// 1. Update the list component (handles arrow keys)
		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)
		cmds = append(cmds, cmd)

		// 2. IMPORTANT: Sync Sidebar Selection to Editor Preview
		if m.list.Index() != m.currentIdx && m.list.Index() < len(m.notes) {
			m.currentIdx = m.list.Index()
			m.textarea.SetValue(m.notes[m.currentIdx].Content)
		}

	case stateEditing:
		if msg, ok := msg.(tea.KeyMsg); ok {
			switch msg.String() {
			case "esc":
				m.notes[m.currentIdx].Content = m.textarea.Value()
				m.notes[m.currentIdx].LastSaved = time.Now()
				
				// Sync the list item description (the timestamp)
				items := m.list.Items()
				items[m.currentIdx] = m.notes[m.currentIdx]
				m.list.SetItems(items)
				
				m.state = stateBrowsing
				m.textarea.Blur()
				saveNotes(m.notes)
				return m, nil
				// i had to do it manual because the automatic using shortcuts didn't work for me
			case "ctrl+z": // Manual Undo
				if len(m.undoStack) > 0 {
					m.redoStack = append(m.redoStack, m.textarea.Value())
					prev := m.undoStack[len(m.undoStack)-1]
					m.undoStack = m.undoStack[:len(m.undoStack)-1]
					m.textarea.SetValue(prev)
				}
				return m, nil
				
			case "ctrl+y": // Manual Redo
				if len(m.redoStack) > 0 {
					m.undoStack = append(m.undoStack, m.textarea.Value())
					next := m.redoStack[len(m.redoStack)-1]
					m.redoStack = m.redoStack[:len(m.redoStack)-1]
					m.textarea.SetValue(next)
				}
				return m, nil
			}
		}

		oldVal := m.textarea.Value()
		var cmd tea.Cmd
		m.textarea, cmd = m.textarea.Update(msg)
		
		// Record history for Undo
		if m.textarea.Value() != oldVal {
			m.undoStack = append(m.undoStack, oldVal)
			if len(m.undoStack) > 50 { m.undoStack = m.undoStack[1:] }
		}
		cmds = append(cmds, cmd)

	case stateRenaming:
		if msg, ok := msg.(tea.KeyMsg); ok {
			if msg.String() == "enter" {
				m.notes[m.currentIdx].Title = m.textinput.Value()
				m.state = stateBrowsing
				items := m.list.Items()
				items[m.currentIdx] = m.notes[m.currentIdx]
				m.list.SetItems(items)
				saveNotes(m.notes)
				return m, nil
			}
			if msg.String() == "esc" {
				m.state = stateBrowsing
				return m, nil
			}
		}
		var cmd tea.Cmd
		m.textinput, cmd = m.textinput.Update(msg)
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

func (m Model) View() string {
	if m.width == 0 { return "Initializing..." }

	// Highlight borders based on activity
	sColor, eColor := inactiveColor, inactiveColor
	if m.state == stateBrowsing { sColor = activeColor }
	if m.state == stateEditing { eColor = activeColor }

	sidebar := sidebarStyle.BorderForeground(sColor).Render(m.list.View())
	
	var editContent string
	if m.state == stateRenaming {
		editContent = fmt.Sprintf("\n Rename Current Note:\n\n %s\n\n (Enter: Save | Esc: Cancel)", m.textinput.View())
	} else {
		editContent = m.textarea.View()
	}
	
	mainView := editorStyle.BorderForeground(eColor).Render(editContent)
	
	help := "Arrows: Nav | Enter: Edit | r: Rename | x: Delete | ctrl+n: New"
	if m.state == stateEditing { help = "Esc: Back | ctrl+z: Undo | ctrl+y: Redo" }

	status := fmt.Sprintf(" %s | Current: %s | Saved: %s", 
		help, 
		m.notes[m.currentIdx].Title, 
		m.notes[m.currentIdx].LastSaved.Format("15:04:05"))

	return appStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		lipgloss.JoinHorizontal(lipgloss.Top, sidebar, mainView),
		statusStyle.Render(status)))
}

func main() {
	if _, err := tea.NewProgram(initialModel(), tea.WithAltScreen()).Run(); err != nil {
		fmt.Println("Critical Error:", err)
		os.Exit(1)
	}
}