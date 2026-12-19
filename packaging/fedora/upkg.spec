Name:           upkg
# x-release-please-start-version
Version:        0.1.0
# x-release-please-end
Release:        1%{?dist}
Summary:        One package command and package catalog for several systems

License:        GPL-3.0-or-later
URL:            https://github.com/sobh/upkg
Source0:        %{url}/archive/v%{version}/%{name}-%{version}.tar.gz

BuildArch:      noarch
BuildRequires:  systemd-rpm-macros
Requires:       coreutils
Requires:       dnf
Requires:       findutils
Requires:       gawk
Requires:       sed
Recommends:     curl
Recommends:     jq

%description
upkg runs the same package commands on Arch Linux, Void Linux, Debian and its
derivatives, Fedora and its relatives, and OpenBSD. Its catalog maps each
package to its name on every system, and groups list packages to install
together. Names not in the catalog are looked up on Repology.

%prep
%autosetup

%build

%install
sh install.sh -s -p %{_prefix} -d %{buildroot}
mkdir -p %{buildroot}/var/cache/upkg

%post
%tmpfiles_create %{name}.conf

%check
UPKG_SYSTEM=fedora sh ./upkg -V
UPKG_SYSTEM=fedora sh ./upkg catalog check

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
