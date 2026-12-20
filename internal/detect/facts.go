// Package detect gathers facts about the machine the program runs on.
package detect

type Facts struct {
	Time            string            `json:"time"`
	Hostname        string            `json:"hostname"`
	Home            string            `json:"home,omitempty"`
	GOARCH          string            `json:"goarch"`
	Kernel          Kernel            `json:"kernel"`
	OSRelease       map[string]string `json:"osRelease"`
	DeviceTreeModel string            `json:"deviceTreeModel"`
	CPUInfo         map[string]string `json:"cpuinfo"`
	MemTotalKB      uint64            `json:"memTotalKB"`
	Paths           map[string]bool   `json:"paths"`
	Framebuffers    []Framebuffer     `json:"framebuffers"`
	Inputs          []InputDevice     `json:"inputs"`
	Processes       []string          `json:"processes"`
	Network         []Interface       `json:"network"`
	Mounts          []Mount           `json:"mounts"`
	Samples         []Sample          `json:"samples"`
	ESSystems       []ESSystem        `json:"esSystems"`
	RomRoots        []RomRoot         `json:"romRoots"`
	Errors          []string          `json:"errors"`
}

type Kernel struct {
	Sysname string `json:"sysname"`
	Release string `json:"release"`
	Version string `json:"version"`
	Machine string `json:"machine"`
}

type Bitfield struct {
	Offset uint32 `json:"offset"`
	Length uint32 `json:"length"`
}

type Framebuffer struct {
	Device     string   `json:"device"`
	ID         string   `json:"id"`
	Width      uint32   `json:"width"`
	Height     uint32   `json:"height"`
	VirtWidth  uint32   `json:"virtualWidth"`
	VirtHeight uint32   `json:"virtualHeight"`
	XOffset    uint32   `json:"xOffset"`
	YOffset    uint32   `json:"yOffset"`
	BPP        uint32   `json:"bpp"`
	Stride     uint32   `json:"stride"`
	MemLen     uint32   `json:"memLen"`
	Rotate     uint32   `json:"rotate"`
	Red        Bitfield `json:"red"`
	Green      Bitfield `json:"green"`
	Blue       Bitfield `json:"blue"`
	Alpha      Bitfield `json:"alpha"`
}

type AbsAxis struct {
	Code int   `json:"code"`
	Min  int32 `json:"min"`
	Max  int32 `json:"max"`
	Flat int32 `json:"flat"`
}

type InputDevice struct {
	Path    string    `json:"path"`
	Name    string    `json:"name"`
	Phys    string    `json:"phys"`
	Bus     uint16    `json:"bus"`
	Vendor  uint16    `json:"vendor"`
	Product uint16    `json:"product"`
	Keys    []int     `json:"keys"`
	Abs     []AbsAxis `json:"abs"`
}

type Interface struct {
	Name  string   `json:"name"`
	Up    bool     `json:"up"`
	Addrs []string `json:"addrs"`
}

type Mount struct {
	Device     string `json:"device"`
	Point      string `json:"point"`
	FSType     string `json:"fstype"`
	Options    string `json:"options"`
	TotalBytes uint64 `json:"totalBytes"`
	FreeBytes  uint64 `json:"freeBytes"`
}

type Sample struct {
	Path    string   `json:"path"`
	IsDir   bool     `json:"isDir"`
	Mode    string   `json:"mode"`
	Size    int64    `json:"size"`
	Entries []string `json:"entries,omitempty"`
	Content string   `json:"content,omitempty"`
}

type ESSystem struct {
	File      string `json:"file"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Extension string `json:"extension"`
}

type RomFolder struct {
	Name       string         `json:"name"`
	Files      int            `json:"files"`
	Extensions map[string]int `json:"extensions"`
}

type RomRoot struct {
	Path    string      `json:"path"`
	Folders []RomFolder `json:"folders"`
}
