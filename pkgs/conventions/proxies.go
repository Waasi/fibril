package conventions

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v3"
)

func ParseProxies(list string) (Proxies, error) {
	var proxies Proxies
	for entry := range strings.SplitSeq(list, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		network, err := parseNetwork(entry)
		if err != nil {
			return Proxies{}, fmt.Errorf("%w: %q is not an IP address or a range such as 10.0.0.0/8", ErrInvalidProxies, entry)
		}
		proxies.trusted = append(proxies.trusted, network)
	}
	return proxies, nil
}

func (proxies Proxies) ClientNetwork(ctx fiber.Ctx) string {
	client, isKnown := netip.AddrFromSlice(ctx.RequestCtx().RemoteIP())
	if !isKnown {
		return ""
	}
	client = client.Unmap()
	for _, hop := range slices.Backward(forwardedFor(ctx)) {
		if !proxies.trust(client) {
			break
		}
		address, err := parseHop(hop)
		if err != nil {
			break
		}
		client = address
	}
	if client.Is4() {
		return client.String()
	}
	return netip.PrefixFrom(client.WithZone(""), networkBits).Masked().String()
}

func (proxies Proxies) trust(address netip.Addr) bool {
	return slices.ContainsFunc(proxies.trusted, func(network netip.Prefix) bool { return network.Contains(address) })
}

func forwardedFor(ctx fiber.Ctx) []string {
	var hops []string
	for _, header := range ctx.Request().Header.PeekAll(fiber.HeaderXForwardedFor) {
		hops = append(hops, strings.Split(string(header), ",")...)
	}
	return hops
}

func parseHop(hop string) (netip.Addr, error) {
	hop = strings.TrimSpace(hop)
	if withPort, err := netip.ParseAddrPort(hop); err == nil {
		return withPort.Addr().Unmap(), nil
	}
	address, err := netip.ParseAddr(hop)
	return address.Unmap(), err
}

func parseNetwork(entry string) (netip.Prefix, error) {
	if !strings.Contains(entry, "/") {
		address, err := netip.ParseAddr(entry)
		if err != nil {
			return netip.Prefix{}, err
		}
		address = address.Unmap()
		return netip.PrefixFrom(address, address.BitLen()), nil
	}
	return netip.ParsePrefix(entry)
}
