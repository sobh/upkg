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

NO_BUILD =		Yes
NO_TEST =		Yes
PKG_ARCH =		*

do-install:
	cd ${WRKSRC} && sh install.sh -p ${PREFIX} -d ${DESTDIR}

.include <bsd.port.mk>
