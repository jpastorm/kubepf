# KubePF - Kubernetes Port-Forward Manager

[![Kubernetes](https://img.shields.io/badge/Kubernetes-326CE5?style=for-the-badge&logo=kubernetes&logoColor=white)](https://kubernetes.io/)
[![Go](https://img.shields.io/badge/Go-00ADD8?style=for-the-badge&logo=go&logoColor=white)](https://golang.org/)
[![Vue.js](https://img.shields.io/badge/Vue.js-4FC08D?style=for-the-badge&logo=vuedotjs&logoColor=white)](https://vuejs.org/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg?style=for-the-badge)](https://opensource.org/licenses/MIT)
[![GitHub release](https://img.shields.io/github/v/release/jpastorm/KubePF?include_prereleases&style=for-the-badge)](https://github.com/jpastorm/KubePF/releases)
[![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg?style=for-the-badge)](https://makeapullrequest.com)

KubePF is a desktop application that simplifies port-forward management in Kubernetes clusters. It allows you to manage multiple port-forwards, organize namespaces into groups, and quickly access pods across your environments.

## 🚀 Features

- 🔄 Manage multiple simultaneous port-forwards
- 📁 Organize namespaces into customizable groups
- ⚡ Quick one-click port-forward setup
- 🔍 Search pods by name
- 🌐 Intuitive and responsive user interface
- 📊 Real-time status of active port-forwards
- 🛠️ Cross-platform support (macOS, Windows, Linux)

## 📦 Installation

### Prerequisites

- [kubectl](https://kubernetes.io/docs/tasks/tools/) installed and configured
- Access to a Kubernetes cluster

### Download

Download the latest version from the [releases](https://github.com/jpastorm/KubePF/releases) section.

### macOS Installation

```bash
# Download the .dmg file
# Open the .dmg and drag KubePF to your Applications folder
```

### Windows Installation

```bash
# Download the .exe installer
# Run the installer and follow the on-screen instructions
```

### Linux Installation

```bash
# Download the .AppImage file
chmod +x KubePF-*.AppImage
./KubePF-*.AppImage
```
## 🛠️ Usage

1. **Start a single port-forward**:
   - Select a namespace
   - Search and select a pod
   - Specify local and remote ports
   - Click "Start Port-Forward"

2. **Manage namespace groups**:
   - Create groups to organize your namespaces
   - Add multiple namespaces to a group
   - Start port-forwards for all pods in a group with a single click

## 📂 Data Storage

The application stores its configuration and database in the following locations:

- **macOS**: `~/Library/Application Support/KubePF/kubepf.db`
- **Linux**: `~/.config/KubePF/kubepf.db`
- **Windows**: `%AppData%\KubePF\kubepf.db` (typically `C:\Users\<your-username>\AppData\Roaming\KubePF\kubepf.db`)

## 🌟 Features in Detail

- **Multi-Port Management**: Handle multiple port-forwards across different namespaces
- **Group Organization**: Create and manage groups of namespaces for better organization
- **Quick Access**: One-click access to frequently used port configurations
- **Real-time Status**: Monitor active port-forwards with live status updates
- **Cross-platform**: Works seamlessly on Windows, macOS, and Linux

## 🚀 Getting Started

### Prerequisites
- Kubernetes cluster access
- `kubectl` configured with appropriate permissions
- Node.js 14+ (for development)
- Go 1.16+ (for development)

### Development Setup

```bash
# Clone the repository
git clone https://github.com/jpastorm/KubePF.git
cd KubePF

# Install dependencies
npm install

# Start development server
wails dev
```

## 🤝 Contributing

We welcome contributions from the community! Here's how you can help:

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add some amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

Please read our [Contribution Guidelines](CONTRIBUTING.md) for details on our code of conduct and the process for submitting pull requests.

## 📄 License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

### Additional Licenses
- [Wails](https://wails.io/) - MIT License
- [Vue.js](https://vuejs.org/) - MIT License
- [Tailwind CSS](https://tailwindcss.com/) - MIT License

## 👥 Contributors

- **Jose Pastor** - [jpastorm](https://github.com/jpastorm)

## 📝 Notes

- This tool requires access to a Kubernetes cluster configured with `kubectl`
- Port-forwards remain active while the application is running
- Ensure you have the necessary permissions to list pods and create port-forwards in the target namespaces