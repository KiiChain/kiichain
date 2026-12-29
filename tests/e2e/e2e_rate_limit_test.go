package e2e

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	sdkmath "cosmossdk.io/math"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

const (
	proposalAddRateLimitAtomFilename    = "proposal_add_rate_limit_atom.json"
	proposalAddRateLimitStakeFilename   = "proposal_add_rate_limit_stake.json"
	proposalUpdateRateLimitAtomFilename = "proposal_update_rate_limit_atom.json"
	proposalResetRateLimitAtomFilename  = "proposal_reset_rate_limit_atom.json"
	proposalRemoveRateLimitAtomFilename = "proposal_remove_rate_limit_atom.json"

	// expiringPacketTimeout is the relative timeout of the packets that are left
	// to time out while the rate limit changes underneath them
	expiringPacketTimeout = 60 * time.Second
)

var (
	expiringPacketAmount = mustNewIntFromString("7000000000000000000") // 7 Kii, times out
	deliveredPacketAmt   = mustNewIntFromString("3000000000000000000") // 3 Kii, delivered
)

func (s *IntegrationTestSuite) writeAddRateLimitAtomProposal(c *chain) {
	template := `
	{
		"messages": [
		 {
		  "@type": "/ratelimit.v1.MsgAddRateLimit",
		  "authority": "%s",
		  "denom": "%s",
		  "channel_or_client_id": "%s",
		  "max_percent_send": "%s",
		  "max_percent_recv": "%s",
		  "duration_hours": "%d"
		 }
		],
		"metadata": "ipfs://CID",
		"deposit": "100akii",
		"title": "Add Rate Limit on (channel-0, akii)",
		"summary": "e2e-test adding an IBC rate limit"
	   }`
	propMsgBody := fmt.Sprintf(template,
		govAuthority,
		akiiDenom,                  // denom: akii
		transferChannel,            // channel_id: channel-0
		sdkmath.NewInt(1).String(), // max_percent_send: 1%
		sdkmath.NewInt(1).String(), // max_percent_recv: 1%
		24,                         // duration_hours: 24
	)

	err := writeFile(filepath.Join(c.validators[0].configDir(), "config", proposalAddRateLimitAtomFilename), []byte(propMsgBody))
	s.Require().NoError(err)
}

func (s *IntegrationTestSuite) writeAddRateLimitStakeProposal(c *chain) {
	template := `
	{
		"messages": [
		 {
		  "@type": "/ratelimit.v1.MsgAddRateLimit",
		  "authority": "%s",
		  "denom": "%s",
		  "channel_or_client_id": "%s",
		  "max_percent_send": "%s",
		  "max_percent_recv": "%s",
		  "duration_hours": "%d"
		 }
		],
		"metadata": "ipfs://CID",
		"deposit": "100akii",
		"title": "Add Rate Limit on (channel-0, stake)",
		"summary": "e2e-test adding an IBC rate limit"
	   }`
	propMsgBody := fmt.Sprintf(template,
		govAuthority,
		stakeDenom,                  // denom: stake
		transferChannel,             // channel_id: channel-0
		sdkmath.NewInt(10).String(), // max_percent_send: 10%
		sdkmath.NewInt(5).String(),  // max_percent_recv: 5%
		6,                           // duration_hours: 6
	)

	err := writeFile(filepath.Join(c.validators[0].configDir(), "config", proposalAddRateLimitStakeFilename), []byte(propMsgBody))
	s.Require().NoError(err)
}

func (s *IntegrationTestSuite) writeUpdateRateLimitAtomProposal(c *chain) {
	template := `
	{
		"messages": [
		 {
		  "@type": "/ratelimit.v1.MsgUpdateRateLimit",
		  "authority": "%s",
		  "denom": "%s",
		  "channel_or_client_id": "%s",
		  "max_percent_send": "%s",
		  "max_percent_recv": "%s",
		  "duration_hours": "%d"
		 }
		],
		"metadata": "ipfs://CID",
		"deposit": "100akii",
		"title": "Update Rate Limit on (channel-0, akii)",
		"summary": "e2e-test updating an IBC rate limit"
	   }`
	propMsgBody := fmt.Sprintf(template,
		govAuthority,
		akiiDenom,                  // denom: akii
		transferChannel,            // channel_id: channel-0
		sdkmath.NewInt(2).String(), // max_percent_send: 2%
		sdkmath.NewInt(1).String(), // max_percent_recv: 1%
		6,                          // duration_hours: 6
	)

	err := writeFile(filepath.Join(c.validators[0].configDir(), "config", proposalUpdateRateLimitAtomFilename), []byte(propMsgBody))
	s.Require().NoError(err)
}

func (s *IntegrationTestSuite) writeResetRateLimitAtomProposal(c *chain) {
	template := `
	{
		"messages": [
		 {
		  "@type": "/ratelimit.v1.MsgResetRateLimit",
		  "authority": "%s",
		  "denom": "%s",
		  "channel_or_client_id": "%s"
		 }
		],
		"metadata": "ipfs://CID",
		"deposit": "100akii",
		"title": "Reset Rate Limit on (channel-0, akii)",
		"summary": "e2e-test resetting an IBC rate limit"
	   }`
	propMsgBody := fmt.Sprintf(template,
		govAuthority,
		akiiDenom,       // denom: akii
		transferChannel, // channel_id: channel-0
	)

	err := writeFile(filepath.Join(c.validators[0].configDir(), "config", proposalResetRateLimitAtomFilename), []byte(propMsgBody))
	s.Require().NoError(err)
}

func (s *IntegrationTestSuite) writeRemoveRateLimitAtomProposal(c *chain) {
	template := `
	{
		"messages": [
		 {
		  "@type": "/ratelimit.v1.MsgRemoveRateLimit",
		  "authority": "%s",
		  "denom": "%s",
		  "channel_or_client_id": "%s"
		 }
		],
		"metadata": "ipfs://CID",
		"deposit": "100akii",
		"title": "Remove Rate Limit (channel-0, stake)",
		"summary": "e2e-test removing an IBC rate limit"
	   }`
	propMsgBody := fmt.Sprintf(template,
		govAuthority,
		akiiDenom,       // denom: akii
		transferChannel, // channel_id: channel-0
	)

	err := writeFile(filepath.Join(c.validators[0].configDir(), "config", proposalRemoveRateLimitAtomFilename), []byte(propMsgBody))
	s.Require().NoError(err)
}

func (s *IntegrationTestSuite) testAddRateLimits() {
	chainEndpoint := fmt.Sprintf("http://%s", s.valResources[s.chainA.id][0].GetHostPort("1317/tcp"))

	validatorA := s.chainA.validators[0]
	validatorAAddr, _ := validatorA.keyInfo.GetAddress()

	s.writeAddRateLimitAtomProposal(s.chainA)
	proposalCounter++
	submitGovFlags := []string{configFile(proposalAddRateLimitAtomFilename)}
	depositGovFlags := []string{strconv.Itoa(proposalCounter), depositAmount.String()}
	voteGovFlags := []string{strconv.Itoa(proposalCounter), "yes"}

	s.T().Logf("Proposal number: %d", proposalCounter)
	s.T().Logf("Submitting, deposit and vote Gov Proposal: Add IBC rate limit for (channel-0, akii)")
	s.submitGovProposal(chainEndpoint, validatorAAddr.String(), proposalCounter, "ratelimittypes.MsgAddRateLimit", submitGovFlags, depositGovFlags, voteGovFlags, "vote")

	s.Require().Eventually(
		func() bool {
			s.T().Logf("After AddRateLimit proposal (channel-0, akii)")

			rateLimits, err := queryAllRateLimits(chainEndpoint)
			s.Require().NoError(err)
			s.Require().Len(rateLimits, 1)
			s.Require().Equal(transferChannel, rateLimits[0].Path.ChannelOrClientId)
			s.Require().Equal(akiiDenom, rateLimits[0].Path.Denom)
			s.Require().Equal(uint64(24), rateLimits[0].Quota.DurationHours)
			s.Require().Equal(sdkmath.NewInt(1), rateLimits[0].Quota.MaxPercentRecv)
			s.Require().Equal(sdkmath.NewInt(1), rateLimits[0].Quota.MaxPercentSend)

			res, err := queryRateLimit(chainEndpoint, transferChannel, akiiDenom)
			s.Require().NoError(err)
			s.Require().NotNil(res.RateLimit)
			s.Require().Equal(*rateLimits[0].Path, *res.RateLimit.Path)
			s.Require().Equal(*rateLimits[0].Quota, *res.RateLimit.Quota)

			rateLimitsByChainID, err := queryRateLimitsByChainID(chainEndpoint, s.chainB.id)
			s.Require().NoError(err)
			s.Require().Len(rateLimits, 1)
			s.Require().Equal(*rateLimits[0].Path, *rateLimitsByChainID[0].Path)
			s.Require().Equal(*rateLimits[0].Quota, *rateLimitsByChainID[0].Quota)

			return true
		},
		15*time.Second,
		5*time.Second,
	)

	s.writeAddRateLimitStakeProposal(s.chainA)
	proposalCounter++
	submitGovFlags = []string{configFile(proposalAddRateLimitStakeFilename)}
	depositGovFlags = []string{strconv.Itoa(proposalCounter), depositAmount.String()}
	voteGovFlags = []string{strconv.Itoa(proposalCounter), "yes"}

	s.T().Logf("Proposal number: %d", proposalCounter)
	s.T().Logf("Submitting, deposit and vote Gov Proposal: Add IBC rate limit for (channel-0, stake)")
	s.submitGovProposal(chainEndpoint, validatorAAddr.String(), proposalCounter, "ratelimittypes.MsgAddRateLimit", submitGovFlags, depositGovFlags, voteGovFlags, "vote")

	s.Require().Eventually(
		func() bool {
			s.T().Logf("After AddRateLimit proposal (channel-0, stake)")

			rateLimits, err := queryAllRateLimits(chainEndpoint)
			s.Require().NoError(err)
			s.Require().Len(rateLimits, 2)
			// Note: the rate limits are ordered lexicographically by denom
			s.Require().Equal(transferChannel, rateLimits[1].Path.ChannelOrClientId)
			s.Require().Equal(stakeDenom, rateLimits[1].Path.Denom)
			s.Require().Equal(uint64(6), rateLimits[1].Quota.DurationHours)
			s.Require().Equal(sdkmath.NewInt(5), rateLimits[1].Quota.MaxPercentRecv)
			s.Require().Equal(sdkmath.NewInt(10), rateLimits[1].Quota.MaxPercentSend)

			res, err := queryRateLimit(chainEndpoint, transferChannel, stakeDenom)
			s.Require().NoError(err)
			s.Require().NotNil(res.RateLimit)
			s.Require().Equal(*rateLimits[1].Path, *res.RateLimit.Path)
			s.Require().Equal(*rateLimits[1].Quota, *res.RateLimit.Quota)

			return true
		},
		15*time.Second,
		5*time.Second,
	)
}

func (s *IntegrationTestSuite) testUpdateRateLimit() {
	chainEndpoint := fmt.Sprintf("http://%s", s.valResources[s.chainA.id][0].GetHostPort("1317/tcp"))

	validatorA := s.chainA.validators[0]
	validatorAAddr, _ := validatorA.keyInfo.GetAddress()

	s.writeUpdateRateLimitAtomProposal(s.chainA)
	proposalCounter++
	submitGovFlags := []string{configFile(proposalUpdateRateLimitAtomFilename)}
	depositGovFlags := []string{strconv.Itoa(proposalCounter), depositAmount.String()}
	voteGovFlags := []string{strconv.Itoa(proposalCounter), "yes"}

	s.T().Logf("Proposal number: %d", proposalCounter)
	s.T().Logf("Submitting, deposit and vote Gov Proposal: Update IBC rate limit for (channel-0, akii)")
	s.submitGovProposal(chainEndpoint, validatorAAddr.String(), proposalCounter, "ratelimittypes.MsgUpdateRateLimit", submitGovFlags, depositGovFlags, voteGovFlags, "vote")

	s.Require().Eventually(
		func() bool {
			s.T().Logf("After UpdateRateLimit proposal")

			res, err := queryRateLimit(chainEndpoint, transferChannel, akiiDenom)
			s.Require().NoError(err)
			s.Require().NotNil(res.RateLimit)
			s.Require().Equal(sdkmath.NewInt(2), res.RateLimit.Quota.MaxPercentSend)
			s.Require().Equal(uint64(6), res.RateLimit.Quota.DurationHours)

			return true
		},
		15*time.Second,
		5*time.Second,
	)
}

func (s *IntegrationTestSuite) testResetRateLimit() {
	chainEndpoint := fmt.Sprintf("http://%s", s.valResources[s.chainA.id][0].GetHostPort("1317/tcp"))

	validatorA := s.chainA.validators[0]
	validatorAAddr, _ := validatorA.keyInfo.GetAddress()

	s.writeResetRateLimitAtomProposal(s.chainA)
	proposalCounter++
	submitGovFlags := []string{configFile(proposalResetRateLimitAtomFilename)}
	depositGovFlags := []string{strconv.Itoa(proposalCounter), depositAmount.String()}
	voteGovFlags := []string{strconv.Itoa(proposalCounter), "yes"}

	s.T().Logf("Proposal number: %d", proposalCounter)
	s.T().Logf("Submitting, deposit and vote Gov Proposal: Reset IBC rate limit for (channel-0, akii)")
	s.submitGovProposal(chainEndpoint, validatorAAddr.String(), proposalCounter, "ratelimittypes.MsgResetRateLimit", submitGovFlags, depositGovFlags, voteGovFlags, "vote")

	s.Require().Eventually(
		func() bool {
			s.T().Logf("After ResetRateLimit proposal")

			res, err := queryRateLimit(chainEndpoint, transferChannel, akiiDenom)
			s.Require().NoError(err)
			s.Require().NotNil(res.RateLimit)
			s.Require().Equal(sdkmath.NewInt(0), res.RateLimit.Flow.Inflow)
			s.Require().Equal(sdkmath.NewInt(0), res.RateLimit.Flow.Outflow)

			return true
		},
		15*time.Second,
		5*time.Second,
	)
}

func (s *IntegrationTestSuite) testRemoveRateLimit() {
	chainEndpoint := fmt.Sprintf("http://%s", s.valResources[s.chainA.id][0].GetHostPort("1317/tcp"))

	validatorA := s.chainA.validators[0]
	validatorAAddr, _ := validatorA.keyInfo.GetAddress()

	s.writeRemoveRateLimitAtomProposal(s.chainA)
	proposalCounter++
	submitGovFlags := []string{configFile(proposalRemoveRateLimitAtomFilename)}
	depositGovFlags := []string{strconv.Itoa(proposalCounter), depositAmount.String()}
	voteGovFlags := []string{strconv.Itoa(proposalCounter), "yes"}

	s.T().Logf("Proposal number: %d", proposalCounter)
	s.T().Logf("Submitting, deposit and vote Gov Proposal: Remove IBC rate limit for (channel-0, akii)")
	s.submitGovProposal(chainEndpoint, validatorAAddr.String(), proposalCounter, "ratelimittypes.MsgRemoveRateLimit", submitGovFlags, depositGovFlags, voteGovFlags, "vote")

	s.Require().Eventually(
		func() bool {
			s.T().Logf("After RemoveRateLimit proposal")

			rateLimits, err := queryAllRateLimits(chainEndpoint)
			s.Require().NoError(err)
			s.Require().Len(rateLimits, 1)

			res, err := queryRateLimit(chainEndpoint, transferChannel, akiiDenom)
			s.Require().NoError(err)
			s.Require().Nil(res.RateLimit)

			return true
		},
		15*time.Second,
		5*time.Second,
	)
}

func (s *IntegrationTestSuite) testIBCTransfer(expToFail bool) {
	chainEndpoint := fmt.Sprintf("http://%s", s.valResources[s.chainA.id][0].GetHostPort("1317/tcp"))

	address, _ := s.chainA.validators[0].keyInfo.GetAddress()
	sender := address.String()

	address, _ = s.chainB.validators[0].keyInfo.GetAddress()
	recipient := address.String()

	totalAmount, err := querySupplyOf(chainEndpoint, akiiDenom)
	s.Require().NoError(err)

	threshold := totalAmount.Amount.Mul(sdkmath.NewInt(1)).Quo(sdkmath.NewInt(100))
	tokenAmt := threshold.Add(sdkmath.NewInt(10)).String()
	s.sendIBC(s.chainA, 0, sender, recipient, tokenAmt+akiiDenom, standardFees.String(), "", expToFail)

	if !expToFail {
		s.T().Logf("After successful IBC transfer")

		res, err := queryRateLimit(chainEndpoint, transferChannel, akiiDenom)
		s.Require().NoError(err)
		s.Require().NotNil(res.RateLimit)
		s.Require().Equal(sdkmath.NewInt(0), res.RateLimit.Flow.Inflow)
		s.Require().NotEqual(sdkmath.NewInt(0), res.RateLimit.Flow.Outflow)
	} else {
		time.Sleep(5 * time.Second)
	}
}

// testUpdateRateLimitClearsPendingPackets checks that MsgUpdateRateLimit drops
// the pending send markers of the flow it resets. A packet sent before the
// update that times out after it must not undo outflow counted under the new
// quota.
func (s *IntegrationTestSuite) testUpdateRateLimitClearsPendingPackets() {
	s.Run("update_rate_limit_clears_pending_packets", func() {
		chainEndpoint := fmt.Sprintf("http://%s", s.valResources[s.chainA.id][0].GetHostPort("1317/tcp"))
		sender := s.rateLimitTestSender()
		before, err := getSpecificBalance(chainEndpoint, sender, akiiDenom)
		s.Require().NoError(err)

		outflowBefore := s.akiiRateLimitOutflow(chainEndpoint)
		expiry := s.sendRateLimitTestPacket(expiringPacketAmount, expiringPacketTimeout)
		s.requireAkiiOutflow(chainEndpoint, outflowBefore.Add(expiringPacketAmount))

		// Same quota as before: the update itself is what resets the flow
		s.testUpdateRateLimit()
		s.requireAkiiOutflow(chainEndpoint, sdkmath.ZeroInt())

		vouchersBefore := s.rateLimitTestVouchers()
		s.sendRateLimitTestPacket(deliveredPacketAmt, 0)
		s.requireAkiiOutflow(chainEndpoint, deliveredPacketAmt)

		// The first packet times out and is refunded; the second one is delivered
		s.relayAfterExpiry(expiry, sender, s.expectedBalanceAfterTimeout(before))
		s.requireVoucherReceived(vouchersBefore, deliveredPacketAmt)

		// Without the reset of the pending markers the timeout would subtract the
		// expired packet from the new flow, leaving max(3 - 7, 0) = 0
		s.requireAkiiOutflow(chainEndpoint, deliveredPacketAmt)
	})
}

// testAddRateLimitClearsPendingPackets checks the same for MsgAddRateLimit:
// RemoveRateLimit keeps the pending send markers, so a re-added rate limit must
// drop them, or a late timeout of a packet sent under the removed rate limit
// undoes outflow counted under the new one.
func (s *IntegrationTestSuite) testAddRateLimitClearsPendingPackets() {
	s.Run("add_rate_limit_clears_pending_packets", func() {
		chainEndpoint := fmt.Sprintf("http://%s", s.valResources[s.chainA.id][0].GetHostPort("1317/tcp"))
		sender := s.rateLimitTestSender()
		before, err := getSpecificBalance(chainEndpoint, sender, akiiDenom)
		s.Require().NoError(err)

		outflowBefore := s.akiiRateLimitOutflow(chainEndpoint)
		expiry := s.sendRateLimitTestPacket(expiringPacketAmount, expiringPacketTimeout)
		s.requireAkiiOutflow(chainEndpoint, outflowBefore.Add(expiringPacketAmount))

		s.testRemoveRateLimit()
		s.testReAddRateLimit()

		vouchersBefore := s.rateLimitTestVouchers()
		s.sendRateLimitTestPacket(deliveredPacketAmt, 0)
		s.requireAkiiOutflow(chainEndpoint, deliveredPacketAmt)

		s.relayAfterExpiry(expiry, sender, s.expectedBalanceAfterTimeout(before))
		s.requireVoucherReceived(vouchersBefore, deliveredPacketAmt)
		s.requireAkiiOutflow(chainEndpoint, deliveredPacketAmt)
	})
}

// testReAddRateLimit adds the (channel-0, akii) rate limit again after
// testRemoveRateLimit and checks that it starts with an empty flow.
func (s *IntegrationTestSuite) testReAddRateLimit() {
	chainEndpoint := fmt.Sprintf("http://%s", s.valResources[s.chainA.id][0].GetHostPort("1317/tcp"))

	validatorA := s.chainA.validators[0]
	validatorAAddr, _ := validatorA.keyInfo.GetAddress()

	s.writeAddRateLimitAtomProposal(s.chainA)
	proposalCounter++
	submitGovFlags := []string{configFile(proposalAddRateLimitAtomFilename)}
	depositGovFlags := []string{strconv.Itoa(proposalCounter), depositAmount.String()}
	voteGovFlags := []string{strconv.Itoa(proposalCounter), "yes"}

	s.T().Logf("Proposal number: %d", proposalCounter)
	s.T().Logf("Submitting, deposit and vote Gov Proposal: Add IBC rate limit for (channel-0, akii) again")
	s.submitGovProposal(chainEndpoint, validatorAAddr.String(), proposalCounter, "ratelimittypes.MsgAddRateLimit", submitGovFlags, depositGovFlags, voteGovFlags, "vote")

	s.Require().Eventually(
		func() bool {
			res, err := queryRateLimit(chainEndpoint, transferChannel, akiiDenom)
			if err != nil || res.RateLimit == nil {
				return false
			}
			return res.RateLimit.Flow.Inflow.IsZero() && res.RateLimit.Flow.Outflow.IsZero()
		},
		15*time.Second,
		5*time.Second,
	)
}

// rateLimitTestSender is the chain A account the pending packet tests send
// from. Validator 1 sends no governance txs, so its balance only moves with
// these transfers.
func (s *IntegrationTestSuite) rateLimitTestSender() string {
	address, _ := s.chainA.validators[1].keyInfo.GetAddress()
	return address.String()
}

// rateLimitTestRecipient is the chain B account the pending packet tests send
// to. No other test sends to validator 1, so a clear that also delivers their
// pending packets doesn't change its vouchers.
func (s *IntegrationTestSuite) rateLimitTestRecipient() string {
	address, _ := s.chainB.validators[1].keyInfo.GetAddress()
	return address.String()
}

// rateLimitTestVouchers returns the ibc/ balances of rateLimitTestRecipient.
func (s *IntegrationTestSuite) rateLimitTestVouchers() sdk.Coins {
	chainBEndpoint := fmt.Sprintf("http://%s", s.valResources[s.chainB.id][0].GetHostPort("1317/tcp"))
	balances, err := queryKiichainAllBalances(chainBEndpoint, s.rateLimitTestRecipient())
	s.Require().NoError(err)

	var vouchers sdk.Coins
	for _, c := range balances {
		if strings.HasPrefix(c.Denom, "ibc/") {
			vouchers = vouchers.Add(c)
		}
	}
	return vouchers
}

// requireVoucherReceived clears the channel until one ibc/ balance of
// rateLimitTestRecipient has grown by amount since before. relayAfterExpiry
// stops at the refund, which a clear can land without the receive on chain B.
func (s *IntegrationTestSuite) requireVoucherReceived(before sdk.Coins, amount sdkmath.Int) {
	s.Require().Eventually(
		func() bool {
			s.hermesClearPacket(hermesConfigWithGasPrices, s.chainA.id, transferPort, transferChannel)
			for _, c := range s.rateLimitTestVouchers() {
				if c.Amount.Sub(before.AmountOf(c.Denom)).Equal(amount) {
					return true
				}
			}
			return false
		},
		2*time.Minute,
		10*time.Second,
		"chain B did not receive the %s voucher", amount,
	)
}

// sendRateLimitTestPacket sends amount akii from rateLimitTestSender to chain B.
// A non-zero timeout sets a relative packet timeout, and the returned time is
// after it: once chain B has a block past that time, the packet can only time
// out.
func (s *IntegrationTestSuite) sendRateLimitTestPacket(amount sdkmath.Int, timeout time.Duration) time.Time {
	var extraFlags []string
	if timeout > 0 {
		extraFlags = append(extraFlags, fmt.Sprintf("--packet-timeout-timestamp=%d", timeout.Nanoseconds()))
	}
	s.sendIBC(s.chainA, 1, s.rateLimitTestSender(), s.rateLimitTestRecipient(), amount.String()+akiiDenom, standardFees.String(), "", false, extraFlags...)

	// The CLI computed the timeout from its clock before the tx was sent
	return time.Now().Add(timeout)
}

// expectedBalanceAfterTimeout is the sender balance once both packets of a
// pending packet test are settled: the expiring one refunded, the delivered one
// spent, and the fees of both sends paid.
func (s *IntegrationTestSuite) expectedBalanceAfterTimeout(before sdk.Coin) sdk.Coin {
	return before.Sub(sdk.NewCoin(akiiDenom, deliveredPacketAmt)).Sub(standardFees).Sub(standardFees)
}

// relayAfterExpiry waits until chain B is past expiry, so the relayer can only
// time the expiring packet out, then clears the channel until the sender
// balance shows the refund.
func (s *IntegrationTestSuite) relayAfterExpiry(expiry time.Time, sender string, expectedBalance sdk.Coin) {
	chainAEndpoint := fmt.Sprintf("http://%s", s.valResources[s.chainA.id][0].GetHostPort("1317/tcp"))
	chainBEndpoint := fmt.Sprintf("http://%s", s.valResources[s.chainB.id][0].GetHostPort("1317/tcp"))

	s.Require().Eventually(
		func() bool {
			blockTime, err := queryLatestBlockTime(chainBEndpoint)
			return err == nil && blockTime.After(expiry.Add(5*time.Second))
		},
		3*time.Minute,
		5*time.Second,
		"chain B did not pass the packet timeout",
	)

	s.Require().Eventually(
		func() bool {
			if !s.hermesClearPacket(hermesConfigWithGasPrices, s.chainA.id, transferPort, transferChannel) {
				return false
			}
			balance, err := getSpecificBalance(chainAEndpoint, sender, akiiDenom)
			return err == nil && balance.Equal(expectedBalance)
		},
		2*time.Minute,
		10*time.Second,
		"expired packet was not refunded",
	)
}

// akiiRateLimitOutflow returns the outflow of the (channel-0, akii) rate limit.
func (s *IntegrationTestSuite) akiiRateLimitOutflow(chainEndpoint string) sdkmath.Int {
	res, err := queryRateLimit(chainEndpoint, transferChannel, akiiDenom)
	s.Require().NoError(err)
	s.Require().NotNil(res.RateLimit)
	return res.RateLimit.Flow.Outflow
}

// requireAkiiOutflow waits until the (channel-0, akii) outflow equals want. It
// polls because the packets are sent through validator 1.
func (s *IntegrationTestSuite) requireAkiiOutflow(chainEndpoint string, want sdkmath.Int) {
	s.Require().Eventually(
		func() bool {
			res, err := queryRateLimit(chainEndpoint, transferChannel, akiiDenom)
			return err == nil && res.RateLimit != nil && res.RateLimit.Flow.Outflow.Equal(want)
		},
		time.Minute,
		5*time.Second,
		"akii outflow on %s did not reach %s", transferChannel, want,
	)
}
