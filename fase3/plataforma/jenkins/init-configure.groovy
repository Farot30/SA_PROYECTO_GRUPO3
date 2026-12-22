import jenkins.model.Jenkins
import hudson.security.HudsonPrivateSecurityRealm
import hudson.security.FullControlOnceLoggedInAuthorizationStrategy
import org.csanchez.jenkins.plugins.kubernetes.KubernetesCloud
import org.jenkinsci.plugins.workflow.job.WorkflowJob
import org.jenkinsci.plugins.workflow.cps.CpsScmFlowDefinition
import hudson.plugins.git.GitSCM
import hudson.plugins.git.BranchSpec
import hudson.plugins.git.UserRemoteConfig

def jenkins = Jenkins.get()

// 1. Usuario admin + estrategia de autorización (credenciales vía variables de entorno / K8s Secret)
def adminUser = System.getenv("JENKINS_ADMIN_USER") ?: "admin"
def adminPassword = System.getenv("JENKINS_ADMIN_PASSWORD")

if (!(jenkins.getSecurityRealm() instanceof HudsonPrivateSecurityRealm)) {
    if (!adminPassword?.trim()) {
        throw new IllegalStateException(
            "JENKINS_ADMIN_PASSWORD no está definida. Inyecta el Secret 'jenkins-admin-secret' antes de iniciar Jenkins."
        )
    }
    def realm = new HudsonPrivateSecurityRealm(false)
    realm.createAccount(adminUser, adminPassword)
    jenkins.setSecurityRealm(realm)
}

def strategy = new FullControlOnceLoggedInAuthorizationStrategy()
strategy.setAllowAnonymousRead(false)
jenkins.setAuthorizationStrategy(strategy)

// 2. Kubernetes Cloud en namespace plataforma para agentes dinámicos
def k8sNamespace = System.getenv("JENKINS_AGENT_NAMESPACE") ?: "plataforma"
def existingCloud = jenkins.clouds.find { it.name == "kubernetes" }
if (existingCloud == null) {
    def k8sCloud = new KubernetesCloud("kubernetes")
    k8sCloud.setNamespace(k8sNamespace)
    k8sCloud.setJenkinsUrl("http://jenkins.${k8sNamespace}.svc.cluster.local:8080")
    k8sCloud.setJenkinsTunnel("jenkins.${k8sNamespace}.svc.cluster.local:50000")
    k8sCloud.setContainerCapStr("10")
    jenkins.clouds.add(k8sCloud)
}

// 3. Job Pipeline ticketera-fase3
def jobName = "ticketera-fase3"
def repoUrl = System.getenv("TICKETERA_GIT_REPO") ?: "https://github.com/Farot30/SA_PROYECTO_GRUPO3.git"
def repoBranch = System.getenv("TICKETERA_GIT_BRANCH") ?: "*/develop"

if (jenkins.getItem(jobName) == null) {
    def job = jenkins.createProject(WorkflowJob, jobName)
    def userRemote = new UserRemoteConfig(repoUrl, null, null, null)
    def scm = new GitSCM(
        [userRemote],
        [new BranchSpec(repoBranch)],
        false,
        [],
        null,
        null,
        []
    )
    def flow = new CpsScmFlowDefinition(scm, "fase3/plataforma/jenkins/Jenkinsfile")
    flow.setLightweight(true)
    job.setDefinition(flow)
    job.save()
}

jenkins.save()
println("--> init-configure.groovy (Fase 3) ejecutado correctamente.")
