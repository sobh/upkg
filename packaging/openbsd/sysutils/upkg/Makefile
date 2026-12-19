COMMENT =		one package command and package catalog for several systems

GH_ACCOUNT =		sobh
GH_PROJECT =		upkg
# x-release-please-start-version
GH_TAGNAME =		v0.3.0
# x-release-please-end

CATEGORIES =		sysutils

HOMEPAGE =		https://github.com/sobh/upkg

MAINTAINER =		Mohamed Sobh <m@sobh.dev>

# GPLv3+
PERMIT_PACKAGE =	Yes

WANTLIB =		c pthread

# lang/go for its architectures and environment; upkg has no modules to
# fetch, so it builds with go build, not the module's go install.
MODULES =		lang/go
MODGO_TYPE =		bin

do-build:
	cd ${WRKSRC} && ${MODGO_CMD} build -trimpath -o build/upkg ./cmd/upkg

do-test:
	cd ${WRKSRC} && ${MODGO_CMD} test ./...

do-install:
	cd ${WRKSRC} && sh install.sh -b build/upkg -p ${PREFIX} -d ${DESTDIR}

.include <bsd.port.mk>
