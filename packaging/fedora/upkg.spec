Name:           upkg
# x-release-please-start-version
Version:        0.3.0
# x-release-please-end
Release:        1%{?dist}
Summary:        One package command and package index for several systems

License:        GPL-3.0-or-later
URL:            https://github.com/sobh/upkg
Source0:        %{url}/archive/v%{version}/%{name}-%{version}.tar.gz

# go build without Fedora's Go macros sets no GNU build-id, which the debug
# package needs.
%global debug_package %{nil}

BuildRequires:  gcc
BuildRequires:  golang >= 1.24
BuildRequires:  systemd-rpm-macros
Requires:       dnf

%description
upkg runs the same package commands on Arch Linux, Void Linux, Debian and its
derivatives, Fedora and its relatives, and OpenBSD. Its package index maps each
package to its name on every system, and groups list packages to install
together. Names not in its package files are looked up on Repology.

%prep
%autosetup

%build
# Linked against libc, as PIE, as Fedora's binaries are: a static binary is
# an rpmlint error.
GOFLAGS='-trimpath -mod=vendor -buildmode=pie' go build -o build/upkg ./cmd/upkg

%install
sh install.sh -b build/upkg -s -p %{_prefix} -d %{buildroot}
mkdir -p %{buildroot}/var/cache/upkg

%post
%tmpfiles_create %{name}.conf

%check
go test ./...
UPKG_SYSTEM=fedora ./build/upkg -V
UPKG_SYSTEM=fedora UPKG_INDEX=packages ./build/upkg index check

%files
%license LICENSE
%doc README.md
%{_bindir}/upkg
%{_datadir}/upkg/
%{_mandir}/man1/upkg.1*
%{_datadir}/zsh/site-functions/_upkg
%{_datadir}/bash-completion/completions/upkg
%{_datadir}/fish/vendor_completions.d/upkg.fish
%{_unitdir}/upkg-sync.service
%{_unitdir}/upkg-sync.timer
%{_sysusersdir}/upkg.conf
%{_tmpfilesdir}/upkg.conf
%dir %attr(0755,_upkg,_upkg) /var/cache/upkg

# The release workflow adds the changelog entry for the version it builds.
%changelog
