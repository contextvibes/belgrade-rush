# Secure taxi: how a taxi proves it is private, and what it earns

Must an attendee's Cloud Run taxi be public, or does the referee call it with its own identity?
And does a more secure taxi earn more? This is the design behind the answer the game gives: a
taxi may be private, called with the referee's identity, and a taxi the referee can **prove**
private earns a factor on each fare. The code is `cmd/referee/idtoken.go` (the identity),
`cmd/referee/runread.go` (the read of a taxi's service) and `cmd/referee/proof.go` (the proof
and the factor).

**Status.** Way D (§ 3) is built: step 5 of the guide makes a taxi private, and the referee
proves it (§ 4) and pays the factor (§ 5.2). This document was written before the first run, so
its (I) and (E) marks and the list in § 6 are as they stood then; it does not record the answers.

**How to read it.** Google's documentation was read first-hand as raw page text in November
2026; quotes are from it. **(I)** marks an inference, **(E)** an estimate, **(C)** a number left
to choose. None is a measurement unless it says so.

**Quotations.** The quoted Google Cloud documentation is licensed under the Creative Commons
Attribution 4.0 License ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)); each quote
names the page it is from, and the quotes are Google's words, not this repository's, so its MIT
licence does not cover them.

---

## 1. The taxi is an interface

A taxi is whatever answers one request: `POST <url>/move`, a JSON body of `MoveReq` (`you`: id,
name, landmark, score; `passengers`; `travel_s`; `rivals_at`), and a JSON answer of `MoveResp`
(`action`: `pickup`, `goto` or `wait`, with `passenger` or `landmark`), `200` within the
referee's `-timeout`, 800 ms by default (`cmd/referee/game.go`, `cmd/referee/main.go`). The
referee knows nothing else about a taxi: no host, no language. The guide calls it that too:
`cmd/referee/web/workshop/own-car.html`.

So the question is one thing: who may call this interface. The request and the answer stay the
same in every way of § 3; only the caller allowed through changes, and with it what the referee
must send (nothing, a secret, or a Google-signed token) and what it can prove (§ 4) **(I)**.

The board has three classes of taxi: hosted (driven by the hosted-taxi service, settings only),
Cloud Run (an attendee's own service on `.run.app`) and open (any other public HTTPS URL).

---

## 2. Google's mechanics, read first-hand

All pages under `https://docs.cloud.google.com`.

### 2.1 Service-to-service authentication

`/run/docs/authenticating/service-to-service`:
- *"the request must present proof of the calling service's identity. To do this, configure your calling service to add a Google-signed OpenID Connect ID token as part of the request."*
- *"you configure the receiving service to accept requests from the calling service by making the calling service's service account a principal on the receiving service. Then you grant that service account the Cloud Run Invoker (roles/run.invoker) role."* The command: `gcloud run services add-iam-policy-binding RECEIVING_SERVICE --member='serviceAccount:CALLING_SERVICE_IDENTITY' --role='roles/run.invoker'`.
- *"Set the audience claim (aud) to the URL of the receiving service or a configured custom audience."* and *"Custom domains are not supported for the aud value."*
- Headers: *"An Authorization: Bearer ID_TOKEN header."* or *"An X-Serverless-Authorization: Bearer ID_TOKEN header."*, the second of which *"removes the signature before passing the token to the user container."*
- From the metadata server: `http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/identity?audience=[AUDIENCE]` with `Metadata-Flavor: Google`.
- *"ID tokens are JSON Web Tokens (JWTs) that expire approximately an hour after creation. If you fetch tokens from the metadata server, you will always get a valid token. If you choose to cache tokens yourself, you can decode the token and check the exp time"*.
- **Not found on this page:** a caller in another project. No project boundary is named either
  way. That a grant to our referee's account works from an attendee's project is **(I)**, untested.

`/run/docs/configuring/custom-audiences`: *"Clients that call an Identity and
Access Management-protected Cloud Run service must provide a valid ID token that includes an
audience (aud) claim matching the receiving service's *.run.app URL."* and the audience *"limits
the risk of a replay attack, where an intercepted token intended for use with one service is
replayed against a different service."* So one token per taxi URL **(I)**.

### 2.2 The roles, and who can grant them

`/run/docs/securing/managing-access`:
- *"By default, only project owners and editors can create, update, delete, or invoke Cloud Run resources, and only project owners and Cloud Run Admins can modify Identity and Access Management (IAM) policies"*, the page's example being *"to make a service public."*
- Cloud Run Viewer: *"Can view services, jobs, job executions, and worker pools. Can get IAM policies."*
- Cloud Run Invoker: *"Can invoke services and jobs, can cancel job executions."*; Cloud Run Service Invoker (`roles/run.servicesInvoker`): *"Can invoke Cloud Run services."*
- *"The allUsers and allAuthenticatedUsers principal types can't be applied at the project level, and instead must be added to each service individually."*

`/iam/docs/roles-permissions/run`: `roles/run.viewer`, *"Can view the state of
all Cloud Run resources, including IAM policies."*, lowest-level resource *"Cloud Run service"*,
with `run.services.get` and `run.services.getIamPolicy` among its permissions. `roles/run.invoker`
and `roles/run.servicesInvoker` both carry `run.routes.invoke`.

**Who can grant in a new project.** The quote above names owners and Cloud Run Admins. That the
attendee who creates a project with their credit is its owner was **not found** on
`/resource-manager/docs/creating-managing-projects` (read; the page holds no
"owner"). It is **(I)**, and the rehearsal measures it.

### 2.3 The two ways to be public

`/run/docs/securing/managing-access`:
- *"Disable the Cloud Run Invoker IAM check (recommended). Assign the Cloud Run Invoker IAM role to the allUsers member type."*
- Of the first: *"Use this solution when the project is subject to the domain restricted sharing constraint in an organization policy."*, with `gcloud run deploy SERVICE_NAME --no-invoker-iam-check`.
- Of the second: *"These instructions won't succeed if your project is under a domain restricted sharing organization policy that restricts granting IAM roles to the allUsers member type"*.

`/run/docs/deploying`: *"allow public access of your service using the
--allow-unauthenticated flag. This assigns the Cloud Run Invoker IAM role to allUsers."* So the
guide's flag today is the second way, the one an organisation policy can refuse.

### 2.4 What the referee can read about a taxi

`/run/docs/reference/rest/v2/projects.locations.services`, fields of a
Service:
- `invokerIamDisabled`: *"Disables IAM permission check for run.routes.invoke for callers of this service."*
- `ingress`: *"Provides the ingress settings for this Service. On output, returns the currently observed ingress settings"*.
- `urls[]`: *"Output only. All URLs serving traffic for this Service."*; `uri`: *"The main URI in which this Service is serving traffic."*
- `iapEnabled`: *"IAP settings on the Service."*

`/run/docs/reference/rest/v2/projects.locations.services/getIamPolicy`:
*"Gets the IAM Access Control policy currently in effect for the given Cloud Run Service. This
result does not include any inherited policies."*

### 2.5 What an organisation policy can forbid

`/resource-manager/docs/organization-policy/restricting-domains`:
- *"When domain-restricted sharing is active, only principals that belong to allowed domains or organizations can be granted IAM roles in your Google Cloud organization."*
- *"If your organization was created on or after May 3, 2024, then the iam.allowedPolicyMemberDomains legacy managed constraint is enforced by default, with your domain listed as the only allowed value."*
- *"Sharing data publicly involves the special principals allUsers and allAuthenticatedUsers. If you need to share data publicly while using domain restricted sharing, then you need to add an exception for these principals."*

`/run/docs/securing/managing-access`: *"you can restrict the ability to
disable the Invoker IAM check by using the constraints/run.managed.requireInvokerIam managed
constraint. This constraint is not enforced by default."*
`/organization-policy/reference/org-policy-constraints`, of that constraint:
*"When enforced, this constraint requires the IAM invoker check to be enabled on Cloud Run
services."* The same page lists `constraints/run.allowedIngress` (name read, text not read).

**Our side.** If the referee's project has no organisation, an attendee whose project sits in an organisation with
domain-restricted sharing on cannot grant any role to it **(I: from the quote above; not tried)**.
That reaches both the `run.invoker` grant of § 3 D and the `run.viewer` grant the guide has today.

### 2.6 Network and IAP routes

`/run/docs/securing/ingress`: *"The default ingress paths and ingress setting
allow any resource on the internet to reach your Cloud Run resource."* Of *Internal*: *"Requests
from other sources, including the internet, cannot reach your service or instance at the run.app
URL, custom URL, or custom domain."*, the allowed sources being load balancers, VPC Service
Controls perimeters, VPC networks *"in the same project"*, and a list of Google products *"in the
same project or VPC Service Controls perimeter"*.

`/run/docs/securing/identity-aware-proxy-cloud-run`: *"Manage user or group
access"* inside, outside or with *"No organization"*; *"Deploying services with IAP enabled in a
project without an organization may require initial setup via the Cloud Console."* because *"you
cannot create OAuth clients programmatically."* The page grants `roles/run.invoker` to the IAP
service agent. How a service account caller passes IAP was not read on this page.

---

## 3. The ways a taxi can be reached: who may call the interface

The interface of § 1 does not change in any way below; what changes is who may call it. Each
way is an answer to that question. Minutes are an attendee's, inside a 30-minute start **(E)**. Hours are build **(E)**.

### A. Public, `allUsers` (`--allow-unauthenticated`), as the guide has it

- **Who may call `POST /move`:** anyone on the internet; Google grants the call to `allUsers`.
- **Attendee types:** the deploy command as now.
- **Referee changes:** none.
- **Costs in the room:** 0 minutes more.
- **Does not protect against:** anyone who learns the URL calling `/move` on the attendee's
  credit. Fails outright in a project under domain-restricted sharing (§ 2.3).

### B. Public, invoker check off (`--no-invoker-iam-check`)

- **Who may call `POST /move`:** anyone on the internet; Cloud Run asks no one.
- **Attendee types:** the deploy command with that flag in place of `--allow-unauthenticated`.
- **Referee changes:** none. A guide edit.
- **Costs in the room:** 0 minutes more.
- **Does not protect against:** the same as A. Works under domain-restricted sharing by the page's
  words (§ 2.3); refused where `run.managed.requireInvokerIam` is enforced (§ 2.5).

### C. Public, with a secret the car checks

- **Who may call `POST /move`:** anyone may reach it; only a caller holding the secret gets an
  answer, and the car's own code decides that, not Google.
- **Attendee types:** as B; the secret comes from the referee and the stock car checks it.
- **Referee changes:** one more header in `ask` (a per-taxi value, not the registration token,
  which proves ownership and should not travel to the taxi); the stock car image refuses a call
  without it. About 1 h referee, 1 h car **(E)**.
- **Costs in the room:** 0 minutes for the stock car.
- **Does not protect against:** a car that does not check (the referee cannot see the car's code);
  the secret shared or logged by the attendee. Anyone can still reach the service and make it
  start, so requests still bill **(I)**. It changes the stock image.

### D. Private, called with the referee's identity

- **Who may call `POST /move`:** the referee's service account, and whoever else the attendee
  grants `roles/run.invoker`; Cloud Run checks it before the car sees the call.
- **Attendee types:** deploy with `--no-allow-unauthenticated`, then `gcloud run services
  add-iam-policy-binding my-taxi --member "serviceAccount:<referee>" --role roles/run.invoker`
  (§ 2.1). For the proof in § 4, the `run.viewer` grant the guide already has, and the service's
  region at registration.
- **Referee changes:** in `ask`, an ID token per taxi URL from the metadata server, audience the
  URL, cached until about an hour (§ 2.1), sent as `Authorization: Bearer`. The stock car image does not change: the invoker check sits in Cloud Run in front of
  the container **(I: from § 2.1's wording)**.
- **Costs in the room:** one or two more commands, about 2 to 4 minutes, plus waiting for the grant
  to take effect (time not read on any page).
- **Does not protect against:** a forwarder (a private front that calls a public brain
  elsewhere); the attendee granting invoker to another account they publish. Fails for an attendee
  under domain-restricted sharing (§ 2.5), so a company account may not be able to do it at all.
  Cross-project use is not documented (§ 2.1).

### E. Behind IAP on the service

Who may call: users and groups IAP lets through. Built for users and groups (§ 2.6), with console setup in a project with no organisation. How our
service account would pass it was not read. Not a fit for a 30-minute start **(I)**.

### F. Ingress *Internal*, or a load balancer

Who may call: only sources inside the attendee's own network or project. *Internal* refuses the internet, and our referee is in another project with no shared network
(§ 2.6), so it could not reach the taxi **(I)**. A load balancer is more than a 30-minute start holds
**(I)**. Not a way for this workshop.

---

## 4. How the referee proves a taxi is private

The aim: the score cannot be claimed without the work. Three observations the referee can make
from outside, each **documented, not tried**:

1. **An unauthenticated probe.** The referee sends one `POST /move` with no token. A private
   taxi is refused before the container. Which status Cloud Run returns was **not found** on the
   pages read; the rehearsal measures it. *Faked by:* a public taxi whose own code refuses calls
   without a header. That is way C, so the probe alone cannot tell C from D.
2. **A read of the service,** with the `run.viewer` grant (§ 2.2): `services.get` and
   `getIamPolicy` (§ 2.4). A taxi counts as private when `invokerIamDisabled` is not true, no
   binding names `allUsers` or `allAuthenticatedUsers` under any role, and the registered URL is
   one of the service's `urls[]` (so the read is of the service actually played, not another one).
   `getIamPolicy` leaves out inherited policies, but those two principals cannot be granted at the
   project level (§ 2.2), so a project-level public grant cannot hide there. A folder or
   organisation grant was not read **(I)**. *Faked by:* nothing found in the read alone; but it
   is a snapshot.
3. **The referee's own call succeeds.** It already sees this as a normal turn (`ask`).

**Proof = 1, 2 and 3 together, and again later.** An attendee can turn the check off after the
proof, so the referee repeats 2 (and 1) every few minutes **(C: the interval)** and at each
re-point. The read quota of the Cloud Run Admin API was not read.

**What it cannot see:** a forwarder behind the private front; an invoker grant to an account the
attendee shares; two attendees playing one service. None of these makes the entry public, so the
proof still says what it claims: the taxi the referee calls is not callable by strangers **(I)**.

**For C,** only observation 1 is open to the referee, with a wrong secret as well as none. It shows
the car refuses those calls today, nothing more.

---

## 5. What a more secure taxi earns

### 5.1 By class

- **Hosted:** runs on the game's own service, settings only. Nothing for the attendee to
  secure; not eligible.
- **Cloud Run:** the class this is about. D can be proven (§ 4); C only by the probe.
- **Open:** public HTTPS. The referee's identity does not reach it as an IAM grant: there is no
  Cloud Run policy to read. So the open class can at most earn what C earns, and it earns nothing.

### 5.2 What was chosen

- **A factor on each fare.** A proven-private taxi's delivered fares are multiplied by
  `-private-factor` (1.5 by default). Other forms considered: not scoring security at all, or a
  mark on the board with no points.
- **A lost proof stops the factor; the score is kept.** A failed check is forgiven
  `-proof-grace` times in a row (1 by default); one more and the taxi earns ×1 until a check
  passes again.
- **A taxi that only checks a secret or token itself earns no bonus** (way C): its proof would
  be the probe alone.
- **The big screen shows a lock** beside a proven-private taxi.

### 5.3 Costs of earning

- **The `run.viewer` grant is part of the guide,** so the referee can read the service.
- **Fairness.** An attendee on a company account under domain-restricted sharing cannot grant
  either role (§ 2.5), so the factor may reward having a personal account **(I)**. The board
  cannot tell *chose public* from *could not go private*.
- **Latency.** The IAM check may add time to each call against the 800 ms `-timeout`; not
  measured. The factor pays for it.

### 5.4 Numbers left to tune

The factor, the re-check interval (`-read-every`, 3 minutes by default) and the grace are
flags with middle defaults **(C)**; the minutes the grant steps take in the room are **(E)**.

---

## 6. What a rehearsal should measure before D is used in a room

1. A grant of `roles/run.invoker` and `roles/run.viewer`, from a project that is not the
   referee's, to the referee's account, works; and how long until it takes effect.
2. The status Cloud Run returns to the unauthenticated probe.
3. The referee's `services.get` and `getIamPolicy` succeed with the service-level `run.viewer`
   from another project.
4. The time each call gains with the token, against the 800 ms deadline.
5. An attendee who creates a project with a credit can grant both roles (owner, § 2.2).
6. A Workspace account under domain-restricted sharing: which of A, B and D fail.
7. The minutes the grant steps take for someone reading the guide for the first time.
